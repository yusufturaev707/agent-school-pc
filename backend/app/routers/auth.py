"""Admin panelga kirish (login) va joriy foydalanuvchi."""

from fastapi import APIRouter, HTTPException, status
from pydantic import BaseModel

from app import db
from app.deps import UserDep
from app.security import create_access_token, verify_password

router = APIRouter(prefix="/api/auth", tags=["auth"])


class LoginIn(BaseModel):
    username: str
    password: str


class UserOut(BaseModel):
    id: int
    username: str
    full_name: str
    role: str
    region_id: int | None
    district_id: int | None
    school_id: int | None


class LoginOut(BaseModel):
    access_token: str
    user: UserOut


@router.post("/login", response_model=LoginOut)
async def login(body: LoginIn):
    row = await db.pool().fetchrow(
        """SELECT id, username, full_name, role::text AS role, region_id, district_id, school_id, password_hash
           FROM users WHERE username = $1 AND is_active""",
        body.username,
    )
    # Foydalanuvchi yo'q yoki parol xato — bir xil javob (qaysi biri ekanini oshkor qilmaymiz)
    if row is None or not verify_password(body.password, row["password_hash"]):
        raise HTTPException(status.HTTP_401_UNAUTHORIZED, "Login yoki parol noto'g'ri")

    user = {k: v for k, v in dict(row).items() if k != "password_hash"}
    return LoginOut(access_token=create_access_token(row["id"]), user=UserOut(**user))


@router.get("/me", response_model=UserOut)
async def me(user: UserDep):
    return UserOut(**user.__dict__)
