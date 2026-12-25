# Deployment · modular-monolith

Backend **golang** on **postgresql**. Follow [GETTING-STARTED](GETTING-STARTED.md) for the selected setup. Keep the selected schema and run its migration once before starting replicas. Check /ready before switching traffic.

Keep domain state behind the owning module's public facade. Avoid import cycles and direct writes to another module's tables. The API and native worker use one release and one application database.

No email worker is installed. Do not enable SMTP delivery.
