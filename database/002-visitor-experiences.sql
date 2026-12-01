-- Additive migration. Existing clients, custody snapshots and trips remain usable.
CREATE TABLE IF NOT EXISTS host_admission (
 host CHAR(64) CHARACTER SET ascii PRIMARY KEY,
 saved BOOLEAN NOT NULL,
 reason VARCHAR(160) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS visitor_receipts (
 trip CHAR(32) CHARACTER SET ascii NOT NULL,
 id CHAR(32) CHARACTER SET ascii NOT NULL,
 PRIMARY KEY(trip,id)
) ENGINE=InnoDB;
