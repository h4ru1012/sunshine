from fastapi import FastAPI, BackgroundTasks, Header, HTTPException
from dotenv import load_dotenv
import uvicorn, subprocess, os, platform

load_dotenv()
TOKEN = os.environ.get("AGENT_TOKEN")

if TOKEN is None:
    raise SystemExit("no token set.")

os_type = platform.system()

commands = {
    "Darwin": {
        "poweroff": ["sudo", "shutdown", "-h", "now"],
        "reboot": ["sudo", "shutdown", "-r", "now"],
        "suspend": ["pmset", "sleepnow"]
    },
    "Linux": {
        "poweroff": ["sudo", "systemctl", "poweroff"],
        "reboot": ["sudo", "systemctl", "reboot"],
        "suspend": ["sudo", "systemctl", "suspend"]
    },
    "Windows": {
        "poweroff": ["shutdown", "-s", "-t", "0"],
        "reboot": ["shutdown", "-r", "-t", "0"],
        "suspend": ["rundll32.exe", "powrprof.dll,SetSuspendState", "0,1,0"],
    }
}

cmd = commands[os_type]

def check_token(x_token):
    if x_token != TOKEN:
        raise HTTPException(status_code=401)

app = FastAPI()

@app.get("/")
def root():
    return {"service": "Agent", "status": "OK"}

@app.get("/ping")
def ping():
    return {"status": "OK"}

@app.post("/power/{action}")
def power(action: str, background_tasks: BackgroundTasks, x_token: str | None = Header(default=None)):
    check_token(x_token)
    if action not in cmd:
        raise HTTPException(status_code=404)
    background_tasks.add_task(subprocess.run, cmd[action])
    return {"status": "OK"}

uvicorn.run(app, host="0.0.0.0", port=8765)