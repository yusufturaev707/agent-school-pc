import base64
import json
import subprocess
import sys
from pathlib import Path

import pytest
from cryptography import x509
from cryptography.hazmat.primitives import hashes, serialization
from cryptography.hazmat.primitives.asymmetric import ec
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PublicKey
from cryptography.x509.oid import NameOID

from app import security
from app.config import get_settings


@pytest.fixture(scope="module", autouse=True)
def keys(tmp_path_factory, monkeypatch_module):
    out = tmp_path_factory.mktemp("certs")
    script = Path(__file__).resolve().parent.parent / "scripts" / "gen_keys.py"
    subprocess.run([sys.executable, str(script), "--out", str(out)], check=True, capture_output=True)
    monkeypatch_module.setenv("CA_CERT_FILE", str(out / "ca.crt"))
    monkeypatch_module.setenv("CA_KEY_FILE", str(out / "ca.key"))
    monkeypatch_module.setenv("COMMAND_KEY_FILE", str(out / "command.key"))
    for fn in (get_settings, security._command_key, security._ca):
        fn.cache_clear()
    yield out
    for fn in (get_settings, security._command_key, security._ca):
        fn.cache_clear()


@pytest.fixture(scope="module")
def monkeypatch_module():
    mp = pytest.MonkeyPatch()
    yield mp
    mp.undo()


def b64url_decode(s: str) -> bytes:
    return base64.urlsafe_b64decode(s + "=" * (-len(s) % 4))


def test_signed_payload_verifies_with_published_public_key():
    code = security.sign_payload({"t": "uninstall", "d": "dev-1", "n": "abc", "e": 1})
    payload_b64, sig_b64 = code.split(".")
    payload = b64url_decode(payload_b64)

    pub = Ed25519PublicKey.from_public_bytes(base64.b64decode(security.command_public_key_b64()))
    pub.verify(b64url_decode(sig_b64), payload)  # xato bo'lsa InvalidSignature
    assert json.loads(payload)["d"] == "dev-1"


def test_csr_subject_is_overridden_by_device_id():
    key = ec.generate_private_key(ec.SECP256R1())
    csr = (
        x509.CertificateSigningRequestBuilder()
        .subject_name(x509.Name([x509.NameAttribute(NameOID.COMMON_NAME, "attacker-chosen")]))
        .sign(key, hashes.SHA256())
    )
    pem = csr.public_bytes(serialization.Encoding.PEM).decode()

    cert_pem, fingerprint = security.sign_device_csr(pem, "real-device-id")
    cert = x509.load_pem_x509_certificate(cert_pem.encode())
    assert cert.subject.get_attributes_for_oid(NameOID.COMMON_NAME)[0].value == "real-device-id"
    assert len(fingerprint) == 64


def test_password_hashing():
    h = security.hash_password("s3cret")
    assert security.verify_password("s3cret", h)
    assert not security.verify_password("wrong", h)
