"""Xavfsizlik yordamchilari: parollar, JWT, device token, Ed25519 imzo, device sertifikati.

Imzolash formati (buyruqlar va uninstall kodlari uchun):
    payload_bytes = kompakt JSON (UTF-8)
    signature     = Ed25519(payload_bytes)
    natija        = base64url(payload_bytes) + "." + base64url(signature)

Nega JSON'ning o'zini emas, aynan BAYTLARNI imzolaymiz? Go va Python JSON'ni
har xil formatlaydi (bo'shliqlar, kalitlar tartibi). Agent imzoni kelgan
baytlar ustida tekshiradi va shundan keyingina JSON'ni parse qiladi —
"kanonik JSON" muammosi umuman yo'q.
"""

import base64
import hashlib
import json
import secrets
from datetime import UTC, datetime, timedelta
from functools import lru_cache
from pathlib import Path

import bcrypt
import jwt
from cryptography import x509
from cryptography.hazmat.primitives import hashes, serialization
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey
from cryptography.x509.oid import ExtendedKeyUsageOID, NameOID

from app.config import get_settings

# ---------------------------------------------------------------- parollar


def hash_password(password: str) -> str:
    return bcrypt.hashpw(password.encode(), bcrypt.gensalt()).decode()


def verify_password(password: str, password_hash: str) -> bool:
    return bcrypt.checkpw(password.encode(), password_hash.encode())


# ---------------------------------------------------------------- JWT (admin panel)


def create_access_token(user_id: int) -> str:
    s = get_settings()
    now = datetime.now(UTC)
    payload = {"sub": str(user_id), "iat": now, "exp": now + timedelta(minutes=s.jwt_ttl_minutes)}
    return jwt.encode(payload, s.jwt_secret, algorithm="HS256")


def decode_access_token(token: str) -> int:
    """Token to'g'ri bo'lsa user_id qaytaradi, aks holda jwt.PyJWTError ko'taradi."""
    payload = jwt.decode(token, get_settings().jwt_secret, algorithms=["HS256"])
    return int(payload["sub"])


# ---------------------------------------------------------------- device token


def new_device_token() -> str:
    return secrets.token_urlsafe(32)


def hash_token(token: str) -> str:
    """DB'da token emas, uning SHA-256 xeshi saqlanadi (DB o'g'irlansa ham token ochilmaydi)."""
    return hashlib.sha256(token.encode()).hexdigest()


# ---------------------------------------------------------------- Ed25519 imzo


def _b64url(data: bytes) -> str:
    return base64.urlsafe_b64encode(data).rstrip(b"=").decode()


@lru_cache
def _command_key() -> Ed25519PrivateKey:
    pem = Path(get_settings().command_key_file).read_bytes()
    key = serialization.load_pem_private_key(pem, password=None)
    if not isinstance(key, Ed25519PrivateKey):
        raise ValueError("command_key_file Ed25519 kalit bo'lishi kerak")
    return key


def command_public_key_b64() -> str:
    """Agent tekshirishi uchun xom (32 bayt) public key, standart base64."""
    raw = _command_key().public_key().public_bytes(
        serialization.Encoding.Raw, serialization.PublicFormat.Raw
    )
    return base64.b64encode(raw).decode()


def sign_payload(payload: dict) -> str:
    data = json.dumps(payload, separators=(",", ":"), ensure_ascii=False).encode()
    return _b64url(data) + "." + _b64url(_command_key().sign(data))


# ---------------------------------------------------------------- device sertifikati (mTLS)


@lru_cache
def _ca() -> tuple[x509.Certificate, object]:
    s = get_settings()
    cert = x509.load_pem_x509_certificate(Path(s.ca_cert_file).read_bytes())
    key = serialization.load_pem_private_key(Path(s.ca_key_file).read_bytes(), password=None)
    return cert, key


def ca_cert_pem() -> str:
    return _ca()[0].public_bytes(serialization.Encoding.PEM).decode()


def sign_device_csr(csr_pem: str, device_id: str) -> tuple[str, str]:
    """Agent yuborgan CSR'ni CA bilan imzolaydi.

    CSR'dagi subject'ga ishonmaymiz: CN har doim server bergan device_id bo'ladi.
    EMQX `peer_cert_as_clientid = cn` sozlamasi bilan shu CN client ID bo'ladi
    va ACL faqat o'z topic'iga yozishga ruxsat beradi.

    Qaytaradi: (sertifikat PEM, SHA-256 fingerprint)
    """
    csr = x509.load_pem_x509_csr(csr_pem.encode())
    if not csr.is_signature_valid:
        raise ValueError("CSR imzosi noto'g'ri")

    ca_cert, ca_key = _ca()
    now = datetime.now(UTC)
    cert = (
        x509.CertificateBuilder()
        .subject_name(x509.Name([x509.NameAttribute(NameOID.COMMON_NAME, device_id)]))
        .issuer_name(ca_cert.subject)
        .public_key(csr.public_key())
        .serial_number(x509.random_serial_number())
        .not_valid_before(now - timedelta(minutes=5))
        .not_valid_after(now + timedelta(days=get_settings().device_cert_days))
        .add_extension(x509.BasicConstraints(ca=False, path_length=None), critical=True)
        .add_extension(x509.ExtendedKeyUsage([ExtendedKeyUsageOID.CLIENT_AUTH]), critical=False)
        .sign(ca_key, hashes.SHA256())
    )
    fingerprint = cert.fingerprint(hashes.SHA256()).hex()
    return cert.public_bytes(serialization.Encoding.PEM).decode(), fingerprint
