# Разработка и развертывание высоконагруженного сервиса с ИИ-оптимизацией на Go в Kubernetes

## О проекте

В рамках учебного проекта разработан сервис обработки данных
IoT-устройств на языке Go.

Сервис принимает метрики CPU и RPS, прогнозирует их значения
с помощью скользящего среднего и выявляет аномалии методом Z-score.

Для хранения истории и кэширования результатов используется Redis.
Приложение развёрнуто в Kubernetes с возможностью автоматического
масштабирования от 2 до 5 реплик.

## Используемые технологии

- Go, Redis
- Docker, Kubernetes, Minikube, HPA, NGINX Ingress
- Prometheus, Grafana, Alertmanager
- ApacheBench, Locust, pprof

## Структура проекта

- main.go — обработка HTTP-запросов
- analytics.go — прогнозирование и выявление аномалий
- redis.go — работа с Redis
- metrics.go — сбор метрик
- k8s/ — конфигурация Kubernetes
- logs/ — результаты нагрузочного тестирования
- accuracy.ps1 — проверка точности аналитики
- locustfile.py — сценарий нагрузочного тестирования

## Запуск

Для запуска необходимы Docker и Minikube.

```powershell
minikube start --driver=docker --cpus=2 --memory=4096
minikube addons enable ingress
minikube addons enable metrics-server

docker build -t go-service:local .
minikube image load go-service:local

minikube kubectl -- apply -f k8s/app.yaml
minikube kubectl -- apply -f k8s/monitoring.yaml
minikube kubectl -- apply -f k8s/grafana.yaml
```

Проверка состояния приложения:

```powershell
minikube kubectl -- -n iot get pods,svc,hpa,ingress
```

Для доступа к сервисам выполнить в отдельных терминалах:

```powershell
minikube kubectl -- -n iot port-forward svc/go-service 8081:8080
minikube kubectl -- -n iot port-forward svc/grafana 3000:3000
minikube kubectl -- -n iot port-forward svc/prometheus 9090:9090
```

## Тестирование

Проверка точности аналитики:

```powershell
powershell -NoProfile -File .\accuracy.ps1
```

Нагрузочное тестирование ApacheBench:

```powershell
minikube kubectl -- apply -f k8s/benchmark.yaml
```

Нагрузочное тестирование Locust:

```powershell
minikube kubectl -- -n iot create configmap locust-script --from-file=locustfile.py --dry-run=client -o yaml | minikube kubectl -- apply -f -
minikube kubectl -- apply -f k8s/locust1000.yaml
minikube kubectl -- -n iot logs -f job/locust-1000 --pod-running-timeout=180s
```

Проверка эффективности кэширования:

```powershell
minikube kubectl -- apply -f k8s/cache-test.yaml
```

При повторном запуске тестов необходимо удалить соответствующий
завершённый Job, предварительно сохранив его логи.

## Результаты

- ApacheBench: 2030,47 RPS.
- Locust: 953,56 RPS за 5 минут, p95 — 200 мс.
- Количество ошибок при нагрузочном тестировании — 0.
- Recall на синтетических данных — 100%.
- MAPE для CPU — 7,03%, для RPS — 7,50%.
- Снижение средней задержки при кэшировании — 41,9%.
- Автоматическое масштабирование с 2 до 5 реплик.

Тестирование проводилось локально в Minikube
с выделенными 2 CPU и 4 ГБ памяти.

Развёртывание выполнено через YAML-манифесты, поскольку
запуск Helm был заблокирован политикой Windows.

Подробные результаты нагрузочных тестов находятся в папке logs.

## Автор

Хлоповских А. Ю.