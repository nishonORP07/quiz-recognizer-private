import os
import re
import json
import base64
import logging
from typing import Optional, List
from fastapi import FastAPI, UploadFile, File, Form, HTTPException
from fastapi.middleware.cors import CORSMiddleware
from pydantic import BaseModel
import httpx

logging.basicConfig(level=logging.INFO, format="%(asctime)s [%(levelname)s] %(message)s")
logger = logging.getLogger("quiz-recognizer")

OPENAI_API_KEY = os.getenv("OPENAI_API_KEY", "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")
OPENAI_MODEL = os.getenv("OPENAI_MODEL", "gpt-4o-mini")

app = FastAPI(title="Quiz Question Recognizer API", version="1.0.0")

app.add_middleware(
    CORSMiddleware,
    allow_origins=["*"],
    allow_credentials=True,
    allow_methods=["*"],
    allow_headers=["*"],
)

class RecognitionResponse(BaseModel):
    status: str
    answer_letter: str
    question_text: str
    options: List[str]
    explanation: str
    color_hint: str

@app.get("/api/health")
async def health_check():
    return {
        "status": "ok",
        "service": "quiz-recognizer",
        "model": OPENAI_MODEL,
        "openai_configured": bool(OPENAI_API_KEY)
    }

SYSTEM_PROMPT = """You are an expert test & quiz solver.
Analyze the image containing a test question with multiple choice options (A, B, C, D, etc.).
Extract:
1. Question text
2. Options listed in the image
3. The single correct option letter (strictly one of: A, B, C, D)
4. Concise clear explanation of why this answer is correct.

Output strictly valid JSON with this exact schema:
{
  "answer_letter": "A",
  "question_text": "extracted question",
  "options": ["A) option 1", "B) option 2", "C) option 3", "D) option 4"],
  "explanation": "brief explanation"
}
Only output the JSON object, no markdown codeblocks, no extra commentary.
"""

def map_letter_to_color(letter: str) -> str:
    letter = (letter or "").strip().upper()
    mapping = {
        "A": "green",
        "B": "red",
        "C": "blue",
        "D": "yellow"
    }
    return mapping.get(letter, "gray")

async def analyze_image_with_openai(image_bytes: bytes, mime_type: str = "image/jpeg") -> dict:
    if not OPENAI_API_KEY:
        raise HTTPException(status_code=500, detail="OPENAI_API_KEY is not configured on the server")
    
    b64_image = base64.b64encode(image_bytes).decode("utf-8")
    data_url = f"data:{mime_type};base64,{b64_image}"

    headers = {
        "Authorization": f"Bearer {OPENAI_API_KEY}",
        "Content-Type": "application/json"
    }

    payload = {
        "model": OPENAI_MODEL,
        "messages": [
            {"role": "system", "content": SYSTEM_PROMPT},
            {
                "role": "user",
                "content": [
                    {"type": "text", "text": "Analyze this test question and determine the correct answer option (A, B, C, or D)."},
                    {
                        "type": "image_url",
                        "image_url": {
                            "url": data_url,
                            "detail": "high"
                        }
                    }
                ]
            }
        ],
        "temperature": 0.1,
        "max_tokens": 1000
    }

    async with httpx.AsyncClient(timeout=45.0) as client:
        try:
            resp = await client.post("https://api.openai.com/v1/chat/completions", headers=headers, json=payload)
        except Exception as e:
            logger.error(f"Failed to communicate with OpenAI: {e}")
            raise HTTPException(status_code=502, detail=f"OpenAI connection error: {str(e)}")

        if resp.status_code != 200:
            logger.error(f"OpenAI error {resp.status_code}: {resp.text}")
            raise HTTPException(status_code=502, detail=f"OpenAI API error: {resp.status_code} - {resp.text}")

        data = resp.json()
        raw_text = data["choices"][0]["message"]["content"].strip()
        
        # Clean potential markdown wrapping ```json ... ```
        clean_json = re.sub(r"^```(?:json)?\s*", "", raw_text, flags=re.MULTILINE)
        clean_json = re.sub(r"\s*```$", "", clean_json, flags=re.MULTILINE).strip()

        try:
            parsed = json.loads(clean_json)
        except Exception as e:
            logger.warning(f"JSON parsing error: {e}, raw text: {raw_text}")
            # Fallback regex extraction
            match = re.search(r'"answer_letter"\s*:\s*"([A-D])"', raw_text, re.IGNORECASE)
            letter = match.group(1).upper() if match else "A"
            parsed = {
                "answer_letter": letter,
                "question_text": "Parsed from image",
                "options": [],
                "explanation": raw_text
            }

        letter = parsed.get("answer_letter", "A").strip().upper()
        if letter not in ["A", "B", "C", "D"]:
            letter = "A"

        return {
            "status": "success",
            "answer_letter": letter,
            "question_text": parsed.get("question_text", ""),
            "options": parsed.get("options", []),
            "explanation": parsed.get("explanation", ""),
            "color_hint": map_letter_to_color(letter)
        }

@app.post("/api/recognize", response_model=RecognitionResponse)
async def recognize_question(
    file: UploadFile = File(...)
):
    if not file.content_type.startswith("image/"):
        raise HTTPException(status_code=400, detail="Only image files are allowed")

    contents = await file.read()
    if len(contents) == 0:
        raise HTTPException(status_code=400, detail="Uploaded file is empty")

    logger.info(f"Processing image {file.filename}, size {len(contents)} bytes")
    result = await analyze_image_with_openai(contents, file.content_type)
    logger.info(f"Answer determined: {result['answer_letter']} (Color: {result['color_hint']})")
    return result

if __name__ == "__main__":
    import uvicorn
    uvicorn.run("main:app", host="0.0.0.0", port=8990, reload=False)
