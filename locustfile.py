from locust import HttpUser, task, constant_throughput
from datetime import datetime, timezone
import random


class MetricUser(HttpUser):
    wait_time = constant_throughput(5)

    @task
    def send_metric(self):
        spike = random.random() < 0.02

        self.client.post("/analyze", json={
            "device": "load-sensor",
            "timestamp": datetime.now(timezone.utc).isoformat(),
            "cpu": 95 if spike else random.uniform(45, 47),
            "rps": 1100 if spike else random.uniform(500, 520)
        })