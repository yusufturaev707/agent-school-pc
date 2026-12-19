"""FastAPI ilovasi. Ishga tushirish:  uvicorn app.main:app --reload"""

import logging
from contextlib import asynccontextmanager

from fastapi import FastAPI
from fastapi.middleware.cors import CORSMiddleware

from app import db, redis_client
from app.config import get_settings
from app.routers import agent, auth, devices, hierarchy, stats, updates, ws

logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(name)s: %(message)s")


@asynccontextmanager
async def lifespan(_: FastAPI):
    await db.connect(get_settings().database_url)
    ws.hub.start()
    yield
    await ws.hub.stop()
    await redis_client.close()
    await db.close()


app = FastAPI(title="Maktab kompyuterlari nazorat tizimi", version="1.0.0", lifespan=lifespan)

app.add_middleware(
    CORSMiddleware,
    allow_origins=get_settings().cors_origins,
    allow_methods=["*"],
    allow_headers=["*"],
)

for r in (auth, hierarchy, devices, stats, updates, agent, ws):
    app.include_router(r.router)


@app.get("/api/health")
async def health():
    return {"ok": True}
