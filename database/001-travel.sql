-- Digital Familiar Travel Hub · MIT. Install in a dedicated InnoDB database.
CREATE TABLE hub_meta (id TINYINT PRIMARY KEY, schema_version INT NOT NULL) ENGINE=InnoDB;
INSERT INTO hub_meta VALUES (1,1);

CREATE TABLE households (
 id CHAR(32) CHARACTER SET ascii PRIMARY KEY,
 label VARCHAR(96) NOT NULL,
 realm_fingerprint CHAR(64) CHARACTER SET ascii NULL UNIQUE,
 secret CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL UNIQUE,
 visibility ENUM('private','invitation','friends','public') NOT NULL DEFAULT 'private',
 capacity INT NOT NULL DEFAULT 0, minutes INT NOT NULL DEFAULT 30,
 social BOOLEAN NOT NULL DEFAULT FALSE,
 souvenirs BOOLEAN NOT NULL DEFAULT FALSE,
 created BIGINT NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE registration_codes (
 secret CHAR(64) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
 expires BIGINT NOT NULL, used CHAR(32) CHARACTER SET ascii NULL
) ENGINE=InnoDB;
CREATE TABLE hosts (
 id CHAR(64) CHARACTER SET ascii PRIMARY KEY,
 household CHAR(32) CHARACTER SET ascii NOT NULL,
 label VARCHAR(96) NOT NULL,
 secret CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL UNIQUE,
 seen BIGINT NOT NULL DEFAULT 0, free_slots INT NOT NULL DEFAULT 0,
 accepting BOOLEAN NOT NULL DEFAULT FALSE, revoked BOOLEAN NOT NULL DEFAULT FALSE,
 FOREIGN KEY (household) REFERENCES households(id), INDEX (household,seen)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE permissions (
 destination CHAR(32) CHARACTER SET ascii NOT NULL,
 origin CHAR(32) CHARACTER SET ascii NOT NULL,
 rule ENUM('friend','invite','block') NOT NULL,
 PRIMARY KEY (destination,origin)
) ENGINE=InnoDB;
CREATE TABLE trips (
 id CHAR(32) CHARACTER SET ascii PRIMARY KEY,
 familiar CHAR(32) CHARACTER SET ascii NOT NULL,
 active_familiar CHAR(32) CHARACTER SET ascii NULL UNIQUE,
 owner CHAR(32) CHARACTER SET ascii NOT NULL,
 source CHAR(64) CHARACTER SET ascii NOT NULL,
 home CHAR(64) CHARACTER SET ascii NOT NULL,
 destination CHAR(64) CHARACTER SET ascii NOT NULL,
 destination_household CHAR(32) CHARACTER SET ascii NOT NULL,
 recovery CHAR(64) CHARACTER SET ascii NULL,
 state ENUM('queued','visiting','waiting','done') NOT NULL,
 epoch BIGINT NOT NULL, revision BIGINT NOT NULL DEFAULT 1,
 secret MEDIUMBLOB NULL, projection TEXT NOT NULL,
 instance CHAR(32) CHARACTER SET ascii NULL, lease BIGINT NOT NULL DEFAULT 0,
 direction_set BIGINT NOT NULL, visit_until BIGINT NOT NULL,
 recall BOOLEAN NOT NULL DEFAULT FALSE, last_sync BIGINT NOT NULL,
 checkpoint TEXT NULL, serial BIGINT NOT NULL DEFAULT 0,
 claimed_by CHAR(64) CHARACTER SET ascii NULL, ack_at BIGINT NULL,
 INDEX(owner,state), INDEX(destination,state), INDEX(destination_household,state),
 INDEX(state,lease), INDEX (familiar,epoch)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE gestures (
 trip CHAR(32) CHARACTER SET ascii NOT NULL,
 id CHAR(32) CHARACTER SET ascii NOT NULL,
 action ENUM('met-residents','souvenir') NOT NULL,
 stamp BIGINT NOT NULL,
 PRIMARY KEY(trip,id)
) ENGINE=InnoDB;
CREATE TABLE cancelled_departures (
 id CHAR(32) CHARACTER SET ascii PRIMARY KEY,
 source CHAR(64) CHARACTER SET ascii NOT NULL
) ENGINE=InnoDB;
CREATE TABLE rate_windows (
 id CHAR(64) CHARACTER SET ascii PRIMARY KEY, bucket BIGINT NOT NULL, attempts INT NOT NULL,
 INDEX (bucket)
) ENGINE=InnoDB;
CREATE TABLE audit (
 id BIGINT PRIMARY KEY AUTO_INCREMENT, stamp BIGINT NOT NULL,
 actor VARCHAR(64) CHARACTER SET ascii NOT NULL, action VARCHAR(30) CHARACTER SET ascii NOT NULL,
 subject VARCHAR(64) CHARACTER SET ascii NOT NULL,
 INDEX(stamp)
) ENGINE=InnoDB;
