-- Additive. Older Hub binaries ignore these tables.
CREATE TABLE IF NOT EXISTS device_pairings (
 secret CHAR(64) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
 household CHAR(32) CHARACTER SET ascii NOT NULL,
 host CHAR(64) CHARACTER SET ascii NOT NULL,
 expires BIGINT NOT NULL,
 used BIGINT NOT NULL DEFAULT 0,
 INDEX (household, expires),
 FOREIGN KEY (household) REFERENCES households(id)
) ENGINE=InnoDB;
CREATE TABLE IF NOT EXISTS household_friend_codes (
 household CHAR(32) CHARACTER SET ascii PRIMARY KEY,
 code CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL UNIQUE,
 FOREIGN KEY (household) REFERENCES households(id)
) ENGINE=InnoDB;
CREATE TABLE IF NOT EXISTS household_friends (
 a CHAR(32) CHARACTER SET ascii NOT NULL,
 b CHAR(32) CHARACTER SET ascii NOT NULL,
 sender CHAR(32) CHARACTER SET ascii NOT NULL,
 state ENUM('pending','accepted','closed') NOT NULL,
 changed BIGINT NOT NULL,
 PRIMARY KEY (a,b), INDEX (b,state),
 FOREIGN KEY (a) REFERENCES households(id),
 FOREIGN KEY (b) REFERENCES households(id)
) ENGINE=InnoDB;
