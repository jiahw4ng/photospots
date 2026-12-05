FROM python:3.12-slim
WORKDIR /app
# CPU-only PyTorch: much smaller than the CUDA build. torch and torchvision
# must come from the same index or their versions won't match.
RUN pip install --no-cache-dir torch torchvision --index-url https://download.pytorch.org/whl/cpu
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt
COPY tagger.py .
# Model weights are downloaded on first run into this directory (a volume).
ENV MODEL_DIR=/models HF_HOME=/models/huggingface PYTHONUNBUFFERED=1
ENTRYPOINT ["python", "tagger.py"]
