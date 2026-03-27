CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE IF NOT EXISTS cities (
    id SMALLSERIAL PRIMARY KEY,
    name TEXT UNIQUE NOT NULL
);

CREATE TABLE IF NOT EXISTS product_types (
    id SMALLSERIAL PRIMARY KEY,
    name TEXT UNIQUE NOT NULL
);

CREATE TABLE IF NOT EXISTS reception_statuses (
    id SMALLSERIAL PRIMARY KEY,
    name TEXT UNIQUE NOT NULL
);

CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email TEXT UNIQUE NOT NULL,
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS pvz (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    registration_date TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    city_id SMALLINT NOT NULL REFERENCES cities(id)
);

CREATE TABLE IF NOT EXISTS receptions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    date_time TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    pvz_id UUID NOT NULL REFERENCES pvz(id),
    status_id SMALLINT NOT NULL REFERENCES reception_statuses(id)
);

CREATE TABLE IF NOT EXISTS products (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    date_time TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    type_id SMALLINT NOT NULL REFERENCES product_types(id),
    reception_id UUID NOT NULL REFERENCES receptions(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_receptions_pvz_status ON receptions(pvz_id, status_id);
CREATE INDEX IF NOT EXISTS idx_products_reception_date_id ON products(reception_id, date_time DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_receptions_pvz_date ON receptions(pvz_id, date_time DESC);

INSERT INTO cities(name) VALUES ('Москва'), ('Санкт-Петербург'), ('Казань') ON CONFLICT DO NOTHING;
INSERT INTO product_types(name) VALUES ('электроника'), ('одежда'), ('обувь') ON CONFLICT DO NOTHING;
INSERT INTO reception_statuses(name) VALUES ('in_progress'), ('close') ON CONFLICT DO NOTHING;
