"""Server kalitlari va sertifikatlarini yaratadi (bir marta, deploy oldidan):

    python scripts/gen_keys.py --out certs --broker-host mqtt.example.uz

Yaratiladi:
    ca.crt / ca.key           — device sertifikatlarini imzolovchi CA (mTLS)
    broker.crt / broker.key   — EMQX server sertifikati (ca bilan imzolangan)
    worker.crt / worker.key   — ingestion worker'ning client sertifikati
    command.key / command.pub — Ed25519: buyruq va uninstall kodlarini imzolash

MUHIM: ca.key va command.key — eng maxfiy fayllar. Production'da ularni
HSM / Vault'da saqlash tavsiya etiladi. Update relizlarini imzolovchi kalit
BU YERDA EMAS — u faqat build serverda (client/cmd/signtool).
"""

import argparse
import ipaddress
from datetime import UTC, datetime, timedelta
from pathlib import Path

from cryptography import x509
from cryptography.hazmat.primitives import hashes, serialization
from cryptography.hazmat.primitives.asymmetric import ec
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey
from cryptography.x509.oid import ExtendedKeyUsageOID, NameOID


def write_key(path: Path, key) -> None:
    path.write_bytes(
        key.private_bytes(serialization.Encoding.PEM, serialization.PrivateFormat.PKCS8, serialization.NoEncryption())
    )
    path.chmod(0o600)


def write_cert(path: Path, cert: x509.Certificate) -> None:
    path.write_bytes(cert.public_bytes(serialization.Encoding.PEM))


def make_ca(out: Path) -> tuple[x509.Certificate, ec.EllipticCurvePrivateKey]:
    key = ec.generate_private_key(ec.SECP384R1())
    name = x509.Name([x509.NameAttribute(NameOID.COMMON_NAME, "School Agent CA")])
    now = datetime.now(UTC)
    cert = (
        x509.CertificateBuilder()
        .subject_name(name).issuer_name(name).public_key(key.public_key())
        .serial_number(x509.random_serial_number())
        .not_valid_before(now).not_valid_after(now + timedelta(days=3650))
        .add_extension(x509.BasicConstraints(ca=True, path_length=0), critical=True)
        .add_extension(x509.KeyUsage(False, False, False, False, False, True, True, False, False), critical=True)
        .sign(key, hashes.SHA384())
    )
    write_key(out / "ca.key", key)
    write_cert(out / "ca.crt", cert)
    return cert, key


def make_leaf(out: Path, name: str, cn: str, ca_cert, ca_key, server: bool, hosts: list[str] = ()) -> None:
    key = ec.generate_private_key(ec.SECP256R1())
    now = datetime.now(UTC)
    builder = (
        x509.CertificateBuilder()
        .subject_name(x509.Name([x509.NameAttribute(NameOID.COMMON_NAME, cn)]))
        .issuer_name(ca_cert.subject).public_key(key.public_key())
        .serial_number(x509.random_serial_number())
        .not_valid_before(now).not_valid_after(now + timedelta(days=825))
        .add_extension(
            x509.ExtendedKeyUsage([ExtendedKeyUsageOID.SERVER_AUTH if server else ExtendedKeyUsageOID.CLIENT_AUTH]),
            critical=False,
        )
    )
    if hosts:
        sans = []
        for h in hosts:
            try:
                sans.append(x509.IPAddress(ipaddress.ip_address(h)))
            except ValueError:
                sans.append(x509.DNSName(h))
        builder = builder.add_extension(x509.SubjectAlternativeName(sans), critical=False)
    write_key(out / f"{name}.key", key)
    write_cert(out / f"{name}.crt", builder.sign(ca_key, hashes.SHA256()))


def main() -> None:
    p = argparse.ArgumentParser()
    p.add_argument("--out", default="certs")
    p.add_argument("--broker-host", action="append", default=None, help="EMQX DNS nomi yoki IP (bir necha marta)")
    args = p.parse_args()

    out = Path(args.out)
    out.mkdir(parents=True, exist_ok=True)
    if (out / "ca.key").exists():
        raise SystemExit(f"{out}/ca.key allaqachon bor — ustidan yozmaymiz (mavjud device'lar ishlamay qoladi)")

    hosts = args.broker_host or ["localhost", "127.0.0.1", "emqx"]
    ca_cert, ca_key = make_ca(out)
    make_leaf(out, "broker", hosts[0], ca_cert, ca_key, server=True, hosts=hosts)
    make_leaf(out, "worker", "ingest-worker", ca_cert, ca_key, server=False)

    cmd_key = Ed25519PrivateKey.generate()
    write_key(out / "command.key", cmd_key)
    (out / "command.pub").write_bytes(
        cmd_key.public_key().public_bytes(serialization.Encoding.PEM, serialization.PublicFormat.SubjectPublicKeyInfo)
    )
    print(f"Tayyor: {out.resolve()}")


if __name__ == "__main__":
    main()
