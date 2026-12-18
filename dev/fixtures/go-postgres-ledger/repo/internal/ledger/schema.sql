CREATE TABLE IF NOT EXISTS accounts (
    name    text   PRIMARY KEY,
    balance bigint NOT NULL CHECK (balance >= 0)
);
