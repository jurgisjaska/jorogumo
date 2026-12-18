-- sqlfluff dialect: mariadb

--
-- drop everything
--
SET FOREIGN_KEY_CHECKS = 0;
SET @tables = NULL;
SELECT GROUP_CONCAT('`', table_name, '`') INTO @tables
FROM information_schema.tables
WHERE table_schema = 'jorogumo';
SET @query = IF(@tables IS NULL, 'SELECT 1', CONCAT('DROP TABLE IF EXISTS ', @tables));
PREPARE stmt FROM @query;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;
SET FOREIGN_KEY_CHECKS = 1;

--
-- users
--
CREATE OR REPLACE TABLE users
(
    id         UUID         NOT NULL
        PRIMARY KEY,
    email      VARCHAR(128) NOT NULL,
    first_name VARCHAR(64)  NULL,
    last_name  VARCHAR(64)  NULL,
    salt       CHAR(16)     NOT NULL,
    password   TEXT         NOT NULL,
    created_at TIMESTAMP    NOT NULL,
    updated_at TIMESTAMP    NULL ON UPDATE CURRENT_TIMESTAMP(),
    deleted_at TIMESTAMP    NULL,
    CONSTRAINT users_email_uindex
        UNIQUE (email)
);

--
-- characters
--
CREATE OR REPLACE TABLE characters
(
    id                  UUID          NOT NULL
        PRIMARY KEY,
    name                VARCHAR(128)  NOT NULL,
    slug                VARCHAR(128)  NOT NULL,
    persona_description TEXT          NOT NULL,
    system_prompt       LONGTEXT      NOT NULL,
    voice_config        JSON          NULL,
    model_provider      VARCHAR(64)   NOT NULL DEFAULT 'mock',
    model_name          VARCHAR(128)  NOT NULL DEFAULT 'local-mock',
    temperature         DECIMAL(3, 2) NOT NULL DEFAULT 0.70,
    is_active           BOOLEAN       NOT NULL DEFAULT FALSE,
    created_at          TIMESTAMP     NOT NULL,
    updated_at          TIMESTAMP     NULL ON UPDATE CURRENT_TIMESTAMP(),
    deleted_at          TIMESTAMP     NULL,
    CONSTRAINT characters_slug_uindex
        UNIQUE (slug)
);

--
-- prompts
--
CREATE OR REPLACE TABLE prompts
(
    id           UUID         NOT NULL
        PRIMARY KEY,
    character_id UUID         NOT NULL,
    name         VARCHAR(128) NOT NULL,
    prompt_key   VARCHAR(64)  NOT NULL,
    content      LONGTEXT     NOT NULL,
    is_active    BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at   TIMESTAMP    NOT NULL,
    updated_at   TIMESTAMP    NULL ON UPDATE CURRENT_TIMESTAMP(),
    deleted_at   TIMESTAMP    NULL,
    CONSTRAINT prompts_character_key_uindex
        UNIQUE (character_id, prompt_key),
    CONSTRAINT prompts_character_fk
        FOREIGN KEY (character_id) REFERENCES characters (id)
);

--
-- devices
--
CREATE OR REPLACE TABLE devices
(
    id           UUID         NOT NULL
        PRIMARY KEY,
    name         VARCHAR(128) NOT NULL,
    type         VARCHAR(32)  NOT NULL,
    status       VARCHAR(32)  NOT NULL DEFAULT 'offline',
    capabilities JSON         NULL,
    last_seen_at TIMESTAMP    NULL,
    created_at   TIMESTAMP    NOT NULL,
    updated_at   TIMESTAMP    NULL ON UPDATE CURRENT_TIMESTAMP(),
    deleted_at   TIMESTAMP    NULL
);

--
-- settings
--
CREATE OR REPLACE TABLE settings
(
    id            UUID         NOT NULL
        PRIMARY KEY,
    setting_key   VARCHAR(128) NOT NULL,
    setting_value LONGTEXT     NOT NULL,
    description   VARCHAR(255) NULL,
    created_at    TIMESTAMP    NOT NULL,
    updated_at    TIMESTAMP    NULL ON UPDATE CURRENT_TIMESTAMP(),
    deleted_at    TIMESTAMP    NULL,
    CONSTRAINT settings_key_uindex
        UNIQUE (setting_key)
);

--
-- conversations
--
CREATE OR REPLACE TABLE conversations
(
    id           UUID         NOT NULL
        PRIMARY KEY,
    character_id UUID         NOT NULL,
    device_id    UUID         NULL,
    title        VARCHAR(255) NULL,
    created_at   TIMESTAMP    NOT NULL,
    updated_at   TIMESTAMP    NULL ON UPDATE CURRENT_TIMESTAMP(),
    deleted_at   TIMESTAMP    NULL,
    CONSTRAINT conversations_character_fk
        FOREIGN KEY (character_id) REFERENCES characters (id),
    CONSTRAINT conversations_device_fk
        FOREIGN KEY (device_id) REFERENCES devices (id)
);

--
-- messages
--
CREATE OR REPLACE TABLE messages
(
    id              UUID        NOT NULL
        PRIMARY KEY,
    conversation_id UUID        NOT NULL,
    role            VARCHAR(32) NOT NULL,
    content         LONGTEXT    NOT NULL,
    metadata        JSON        NULL,
    created_at      TIMESTAMP   NOT NULL,
    updated_at      TIMESTAMP   NULL ON UPDATE CURRENT_TIMESTAMP(),
    deleted_at      TIMESTAMP   NULL,
    CONSTRAINT messages_conversation_fk
        FOREIGN KEY (conversation_id) REFERENCES conversations (id)
);
