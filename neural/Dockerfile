FROM python:3.12-slim
WORKDIR /app
COPY neural/requirements.txt /app/neural/requirements.txt
RUN pip install --timeout 60 --no-cache-dir pip==25.2
RUN pip install --timeout 60 --retries 8 --resume-retries 20 --no-cache-dir --index-url https://download.pytorch.org/whl/cpu -r neural/requirements.txt
RUN useradd -u 10001 -m odyss && mkdir /models && chown odyss /models
COPY neural /app/neural
USER odyss
ENV MODEL_PATH=/models/lstm-demo.pt PYTHONUNBUFFERED=1
EXPOSE 8083
CMD ["python", "-m", "neural.bootstrap"]
