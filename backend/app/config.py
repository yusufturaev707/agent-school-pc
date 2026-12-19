"""Barcha sozlamalar bitta joyda. Qiymatlar environment yoki `.env` fayldan o'qiladi.

Masalan: DATABASE_URL=postgresql://... uvicorn app.main:app
"""

from functools import lru_cache

from pydantic_settings import BaseSettings, SettingsConfigDict


class Settings(BaseSettings):
    model_config = SettingsConfigDict(env_file=".env", env_file_encoding="utf-8", extra="ignore")

    # --- Ma'lumotlar bazalari ---
    database_url: str = "postgresql://school:school@localhost:5432/school"
    redis_url: str = "redis://localhost:6379/0"

    # --- Admin panel autentifikatsiyasi ---
    jwt_secret: str = "change-me-in-production"
    jwt_ttl_minutes: int = 12 * 60
    cors_origins: list[str] = []  # panel va API bitta domenda (nginx) — CORS kerak emas

    # --- Agent ro'yxatdan o'tishi (installer shu tokenni yuboradi) ---
    enroll_token: str = "change-me-enroll-token"

    # --- MQTT (worker va API buyruq yuborishi uchun) ---
    mqtt_host: str = "localhost"
    mqtt_port: int = 1883
    mqtt_tls: bool = False
    mqtt_ca_file: str | None = None
    mqtt_cert_file: str | None = None
    mqtt_key_file: str | None = None
    mqtt_username: str | None = "ingest-worker"
    mqtt_password: str | None = None

    # Agentlarga enrollment paytida beriladigan tashqi manzillar
    public_mqtt_url: str = "tcp://localhost:1883"

    # --- Kalitlar va sertifikatlar (scripts/gen_keys.py yaratadi) ---
    ca_cert_file: str = "certs/ca.crt"            # device sertifikatlarini imzolovchi CA
    ca_key_file: str = "certs/ca.key"
    command_key_file: str = "certs/command.key"   # Ed25519: buyruq va uninstall kodlarini imzolaydi
    device_cert_days: int = 825

    # --- Online/offline aniqlash ---
    heartbeat_interval_sec: int = 60
    heartbeat_timeout_sec: int = 180   # 3 ta heartbeat kelmasa -> "aloqa yo'q"

    # --- Uninstall kodi qancha amal qiladi ---
    uninstall_code_ttl_minutes: int = 60


@lru_cache
def get_settings() -> Settings:
    return Settings()
