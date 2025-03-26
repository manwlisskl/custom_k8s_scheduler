from python:3.14-rc-alpine 

WORKDIR /app
COPY . .
RUN pip install --no-cache-dir -r requirements.txt

CMD ["python3", "api.py"]