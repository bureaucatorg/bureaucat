FROM mcr.microsoft.com/playwright/python:v1.49.0-noble

RUN python3 -m pip install --no-cache-dir --break-system-packages playwright==1.49.0 pillow==11.0.0

WORKDIR /app
COPY readme_screenshots.py .

ENV HOME=/tmp
USER pwuser
ENTRYPOINT ["python3", "readme_screenshots.py", "--out", "/out"]
