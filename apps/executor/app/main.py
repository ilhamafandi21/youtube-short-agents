from fastapi import FastAPI

app = FastAPI(
    title="YouTube Short Agents - Execution Service",
    version="0.1.0",
    description="Batas layanan runtime Python untuk integrasi paket agent dan orchestrator.",
)


@app.get("/healthz")
def health() -> dict[str, str]:
    return {"status": "ok", "service": "python-executor"}


@app.get("/v1/runtime")
def runtime_status() -> dict[str, str | bool]:
    return {
        "status": "scaffold_only",
        "orchestrator_installed": False,
        "message": "Paket orchestrator belum dipilih. Integrasi dilakukan setelah audit paket.",
    }
