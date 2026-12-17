-- Runs once, when Postgres starts on an empty data folder.
-- Even Postgres Docker image runs init.sql only when its data folder is empty, refer docker compose file.
-- One server on a laptop, and a database per service.
-- In prod may be all service can have their own server, so that these can managed, scaled, upgraded independently.
CREATE DATABASE identity;