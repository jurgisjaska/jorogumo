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
    id         INT UNSIGNED NOT NULL AUTO_INCREMENT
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
    id                  INT UNSIGNED  NOT NULL AUTO_INCREMENT
        PRIMARY KEY,
    name                VARCHAR(128)  NOT NULL,
    slug                VARCHAR(128)  NOT NULL,
    persona_description TEXT          NOT NULL,
    system_prompt       LONGTEXT      NOT NULL,
    model_provider      VARCHAR(64)   NOT NULL DEFAULT 'default',
    model_name          VARCHAR(128)  NOT NULL DEFAULT 'local-mock',
    temperature         DECIMAL(3, 2) NOT NULL DEFAULT 0.70,
    default_expression  VARCHAR(32)   NOT NULL DEFAULT 'idle',
    is_active           BOOLEAN       NOT NULL DEFAULT FALSE,
    created_at          TIMESTAMP     NOT NULL,
    updated_at          TIMESTAMP     NULL ON UPDATE CURRENT_TIMESTAMP(),
    deleted_at          TIMESTAMP     NULL,
    CONSTRAINT characters_slug_uindex
        UNIQUE (slug)
);

--
-- character_voices
--
CREATE OR REPLACE TABLE character_voices
(
    id                INT UNSIGNED  NOT NULL AUTO_INCREMENT
        PRIMARY KEY,
    character_id      INT UNSIGNED  NOT NULL,
    enabled           BOOLEAN       NOT NULL DEFAULT TRUE,
    engine            VARCHAR(32)   NOT NULL DEFAULT 'tts',
    tts_voice         VARCHAR(128)  NOT NULL DEFAULT '',
    ref_audio         VARCHAR(255)  NOT NULL DEFAULT '',
    ref_text          TEXT          NOT NULL DEFAULT '',
    rate              DECIMAL(4, 2) NOT NULL DEFAULT 1.00,
    pitch             DECIMAL(4, 2) NOT NULL DEFAULT 1.00,
    lang              VARCHAR(16)   NOT NULL DEFAULT 'en-US',
    device_voice      VARCHAR(128)  NOT NULL DEFAULT '',
    fx_preset         VARCHAR(32)   NOT NULL DEFAULT 'none',
    fx_musical_chords BOOLEAN       NOT NULL DEFAULT FALSE,
    fx_chord_volume   DECIMAL(4, 2) NOT NULL DEFAULT 0.00,
    fx_metallic       DECIMAL(4, 2) NOT NULL DEFAULT 0.00,
    fx_radio_filter   DECIMAL(4, 2) NOT NULL DEFAULT 0.00,
    fx_reverb         DECIMAL(4, 2) NOT NULL DEFAULT 0.00,
    fx_pitch_shift    DECIMAL(4, 2) NOT NULL DEFAULT 1.00,
    created_at        TIMESTAMP     NOT NULL,
    updated_at        TIMESTAMP     NULL ON UPDATE CURRENT_TIMESTAMP(),
    deleted_at        TIMESTAMP     NULL,
    CONSTRAINT character_voices_character_uindex
        UNIQUE (character_id),
    CONSTRAINT character_voices_character_fk
        FOREIGN KEY (character_id) REFERENCES characters (id) ON DELETE CASCADE
);

--
-- character_emotions
--
CREATE OR REPLACE TABLE character_emotions
(
    id                 INT UNSIGNED  NOT NULL AUTO_INCREMENT
        PRIMARY KEY,
    character_id       INT UNSIGNED  NOT NULL,
    enabled            BOOLEAN       NOT NULL DEFAULT TRUE,
    expressiveness     DECIMAL(4, 2) NOT NULL DEFAULT 0.75,
    neutral_to_default BOOLEAN       NOT NULL DEFAULT TRUE,
    modulate_voice     BOOLEAN       NOT NULL DEFAULT FALSE,
    created_at         TIMESTAMP     NOT NULL,
    updated_at         TIMESTAMP     NULL ON UPDATE CURRENT_TIMESTAMP(),
    deleted_at         TIMESTAMP     NULL,
    CONSTRAINT character_emotions_character_uindex
        UNIQUE (character_id),
    CONSTRAINT character_emotions_character_fk
        FOREIGN KEY (character_id) REFERENCES characters (id) ON DELETE CASCADE
);

--
-- character_emotion_remaps
--
CREATE OR REPLACE TABLE character_emotion_remaps
(
    id                INT UNSIGNED NOT NULL AUTO_INCREMENT
        PRIMARY KEY,
    character_id      INT UNSIGNED NOT NULL,
    source_expression VARCHAR(32)  NOT NULL,
    target_expression VARCHAR(32)  NOT NULL,
    created_at        TIMESTAMP    NOT NULL,
    updated_at        TIMESTAMP    NULL ON UPDATE CURRENT_TIMESTAMP(),
    deleted_at        TIMESTAMP    NULL,
    CONSTRAINT character_emotion_remaps_uindex
        UNIQUE (character_id, source_expression),
    CONSTRAINT character_emotion_remaps_character_fk
        FOREIGN KEY (character_id) REFERENCES characters (id) ON DELETE CASCADE
);

--
-- character_prompts
--
CREATE OR REPLACE TABLE character_prompts
(
    id           INT UNSIGNED NOT NULL AUTO_INCREMENT
        PRIMARY KEY,
    character_id INT UNSIGNED NOT NULL,
    name         VARCHAR(128) NOT NULL,
    prompt_key   VARCHAR(64)  NOT NULL,
    content      LONGTEXT     NOT NULL,
    is_active    BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at   TIMESTAMP    NOT NULL,
    updated_at   TIMESTAMP    NULL ON UPDATE CURRENT_TIMESTAMP(),
    deleted_at   TIMESTAMP    NULL,
    CONSTRAINT character_prompts_key_uindex
        UNIQUE (character_id, prompt_key),
    CONSTRAINT character_prompts_character_fk
        FOREIGN KEY (character_id) REFERENCES characters (id) ON DELETE CASCADE
);

--
-- devices
--
CREATE OR REPLACE TABLE devices
(
    id            INT UNSIGNED NOT NULL AUTO_INCREMENT
        PRIMARY KEY,
    name          VARCHAR(128) NOT NULL,
    type          VARCHAR(32)  NOT NULL,
    status        VARCHAR(32)  NOT NULL DEFAULT 'offline',
    has_display   BOOLEAN      NOT NULL DEFAULT FALSE,
    has_audio_in  BOOLEAN      NOT NULL DEFAULT FALSE,
    has_audio_out BOOLEAN      NOT NULL DEFAULT FALSE,
    has_motion    BOOLEAN      NOT NULL DEFAULT FALSE,
    has_camera    BOOLEAN      NOT NULL DEFAULT FALSE,
    last_seen_at  TIMESTAMP    NULL,
    created_at    TIMESTAMP    NOT NULL,
    updated_at    TIMESTAMP    NULL ON UPDATE CURRENT_TIMESTAMP(),
    deleted_at    TIMESTAMP    NULL
);

--
-- conversations
--
CREATE OR REPLACE TABLE conversations
(
    id                 INT UNSIGNED NOT NULL AUTO_INCREMENT
        PRIMARY KEY,
    character_id       INT UNSIGNED NOT NULL,
    device_id          INT UNSIGNED NULL,
    device_label       VARCHAR(128) NOT NULL DEFAULT '',
    title              VARCHAR(255) NULL,
    ended_at           TIMESTAMP    NULL,
    ended_by_input     VARCHAR(255) NULL,
    ended_device_label VARCHAR(128) NULL,
    created_at         TIMESTAMP    NOT NULL,
    updated_at         TIMESTAMP    NULL ON UPDATE CURRENT_TIMESTAMP(),
    deleted_at         TIMESTAMP    NULL,
    INDEX conversations_character_activity_idx (character_id, updated_at, created_at),
    CONSTRAINT conversations_character_fk
        FOREIGN KEY (character_id) REFERENCES characters (id),
    CONSTRAINT conversations_device_fk
        FOREIGN KEY (device_id) REFERENCES devices (id) ON DELETE SET NULL
);

--
-- messages
--
CREATE OR REPLACE TABLE messages
(
    id              INT UNSIGNED NOT NULL AUTO_INCREMENT
        PRIMARY KEY,
    conversation_id INT UNSIGNED NOT NULL,
    role            VARCHAR(32)  NOT NULL,
    content         LONGTEXT     NOT NULL,
    device_label    VARCHAR(128) NOT NULL DEFAULT '',
    expression      VARCHAR(32)  NOT NULL DEFAULT '',
    provider        VARCHAR(64)  NOT NULL DEFAULT '',
    model_name      VARCHAR(128) NOT NULL DEFAULT '',
    latency_ms      BIGINT       NOT NULL DEFAULT 0,
    prompt_chars    INT          NOT NULL DEFAULT 0,
    error_message   TEXT         NULL,
    created_at      TIMESTAMP    NOT NULL,
    updated_at      TIMESTAMP    NULL ON UPDATE CURRENT_TIMESTAMP(),
    deleted_at      TIMESTAMP    NULL,
    INDEX messages_conversation_created_idx (conversation_id, created_at),
    CONSTRAINT messages_conversation_fk
        FOREIGN KEY (conversation_id) REFERENCES conversations (id) ON DELETE CASCADE
);

--
-- message_tool_calls
--
CREATE OR REPLACE TABLE message_tool_calls
(
    id         INT UNSIGNED NOT NULL AUTO_INCREMENT
        PRIMARY KEY,
    message_id INT UNSIGNED NOT NULL,
    tool_name  VARCHAR(128) NOT NULL,
    call_order INT          NOT NULL DEFAULT 0,
    created_at TIMESTAMP    NOT NULL,
    updated_at TIMESTAMP    NULL ON UPDATE CURRENT_TIMESTAMP(),
    deleted_at TIMESTAMP    NULL,
    INDEX message_tool_calls_message_order_idx (message_id, call_order),
    CONSTRAINT message_tool_calls_message_fk
        FOREIGN KEY (message_id) REFERENCES messages (id) ON DELETE CASCADE
);

--
-- speech_utterances
--
CREATE OR REPLACE TABLE speech_utterances
(
    id                  INT UNSIGNED    NOT NULL AUTO_INCREMENT
        PRIMARY KEY,
    sequence_no         BIGINT UNSIGNED NOT NULL,
    character_id        INT UNSIGNED    NULL,
    text                LONGTEXT        NOT NULL,
    expression          VARCHAR(32)     NOT NULL DEFAULT 'idle',
    source              VARCHAR(64)     NOT NULL DEFAULT '',
    device_label        VARCHAR(128)    NOT NULL DEFAULT '',
    target_device_label VARCHAR(128)    NOT NULL DEFAULT '',
    heard               TEXT            NOT NULL DEFAULT '',
    prompt_chars        INT             NOT NULL DEFAULT 0,
    provider            VARCHAR(64)     NOT NULL DEFAULT '',
    model_name          VARCHAR(128)    NOT NULL DEFAULT '',
    latency_ms          BIGINT          NOT NULL DEFAULT 0,
    interrupt           BOOLEAN         NOT NULL DEFAULT FALSE,
    expect_follow_up    BOOLEAN         NOT NULL DEFAULT FALSE,
    created_at          TIMESTAMP       NOT NULL,
    updated_at          TIMESTAMP       NULL ON UPDATE CURRENT_TIMESTAMP(),
    deleted_at          TIMESTAMP       NULL,
    CONSTRAINT speech_utterances_sequence_uindex
        UNIQUE (sequence_no),
    INDEX speech_utterances_character_idx (character_id),
    CONSTRAINT speech_utterances_character_fk
        FOREIGN KEY (character_id) REFERENCES characters (id) ON DELETE SET NULL
);

--
-- speech_segments
--
CREATE OR REPLACE TABLE speech_segments
(
    id            INT UNSIGNED NOT NULL AUTO_INCREMENT
        PRIMARY KEY,
    utterance_id  INT UNSIGNED NOT NULL,
    segment_order INT          NOT NULL DEFAULT 0,
    text          TEXT         NOT NULL,
    expression    VARCHAR(32)  NOT NULL DEFAULT 'idle',
    created_at    TIMESTAMP    NOT NULL,
    updated_at    TIMESTAMP    NULL ON UPDATE CURRENT_TIMESTAMP(),
    deleted_at    TIMESTAMP    NULL,
    INDEX speech_segments_utterance_order_idx (utterance_id, segment_order),
    CONSTRAINT speech_segments_utterance_fk
        FOREIGN KEY (utterance_id) REFERENCES speech_utterances (id) ON DELETE CASCADE
);

--
-- tools
--
CREATE OR REPLACE TABLE tools
(
    id                 INT UNSIGNED    NOT NULL AUTO_INCREMENT
        PRIMARY KEY,
    name               VARCHAR(128)    NOT NULL,
    display_name       VARCHAR(128)    NOT NULL,
    description        TEXT            NOT NULL,
    category           VARCHAR(64)     NOT NULL DEFAULT 'system',
    kind               VARCHAR(32)     NOT NULL DEFAULT 'builtin',
    is_builtin         BOOLEAN         NOT NULL DEFAULT FALSE,
    is_enabled         BOOLEAN         NOT NULL DEFAULT TRUE,
    http_method        VARCHAR(16)     NOT NULL DEFAULT '',
    http_url           VARCHAR(1024)   NOT NULL DEFAULT '',
    http_body_template TEXT            NOT NULL DEFAULT '',
    command_template   TEXT            NOT NULL DEFAULT '',
    timeout_seconds    INT             NOT NULL DEFAULT 10,
    call_count         BIGINT UNSIGNED NOT NULL DEFAULT 0,
    last_called_at     TIMESTAMP       NULL,
    last_error         TEXT            NULL,
    created_at         TIMESTAMP       NOT NULL,
    updated_at         TIMESTAMP       NULL ON UPDATE CURRENT_TIMESTAMP(),
    deleted_at         TIMESTAMP       NULL,
    CONSTRAINT tools_name_uindex
        UNIQUE (name)
);

--
-- tool_parameters
--
CREATE OR REPLACE TABLE tool_parameters
(
    id            INT UNSIGNED NOT NULL AUTO_INCREMENT
        PRIMARY KEY,
    tool_id       INT UNSIGNED NOT NULL,
    param_name    VARCHAR(64)  NOT NULL,
    param_type    VARCHAR(32)  NOT NULL DEFAULT 'string',
    description   VARCHAR(255) NOT NULL DEFAULT '',
    is_required   BOOLEAN      NOT NULL DEFAULT FALSE,
    default_value VARCHAR(255) NOT NULL DEFAULT '',
    param_order   INT          NOT NULL DEFAULT 0,
    created_at    TIMESTAMP    NOT NULL,
    updated_at    TIMESTAMP    NULL ON UPDATE CURRENT_TIMESTAMP(),
    deleted_at    TIMESTAMP    NULL,
    CONSTRAINT tool_parameters_name_uindex
        UNIQUE (tool_id, param_name),
    INDEX tool_parameters_order_idx (tool_id, param_order),
    CONSTRAINT tool_parameters_tool_fk
        FOREIGN KEY (tool_id) REFERENCES tools (id) ON DELETE CASCADE
);

--
-- tool_headers
--
CREATE OR REPLACE TABLE tool_headers
(
    id           INT UNSIGNED  NOT NULL AUTO_INCREMENT
        PRIMARY KEY,
    tool_id      INT UNSIGNED  NOT NULL,
    header_name  VARCHAR(128)  NOT NULL,
    header_value VARCHAR(1024) NOT NULL DEFAULT '',
    created_at   TIMESTAMP     NOT NULL,
    updated_at   TIMESTAMP     NULL ON UPDATE CURRENT_TIMESTAMP(),
    deleted_at   TIMESTAMP     NULL,
    CONSTRAINT tool_headers_name_uindex
        UNIQUE (tool_id, header_name),
    CONSTRAINT tool_headers_tool_fk
        FOREIGN KEY (tool_id) REFERENCES tools (id) ON DELETE CASCADE
);

--
-- commands
--
CREATE OR REPLACE TABLE commands
(
    id                INT UNSIGNED    NOT NULL AUTO_INCREMENT
        PRIMARY KEY,
    name              VARCHAR(128)    NOT NULL,
    display_name      VARCHAR(128)    NOT NULL,
    description       TEXT            NOT NULL,
    action_type       VARCHAR(32)     NOT NULL,
    is_builtin        BOOLEAN         NOT NULL DEFAULT FALSE,
    is_enabled        BOOLEAN         NOT NULL DEFAULT TRUE,
    reply_template    TEXT            NOT NULL DEFAULT '',
    target_expression VARCHAR(32)     NOT NULL DEFAULT '',
    target_tool_name  VARCHAR(128)    NOT NULL DEFAULT '',
    match_count       BIGINT UNSIGNED NOT NULL DEFAULT 0,
    last_matched_at   TIMESTAMP       NULL,
    created_at        TIMESTAMP       NOT NULL,
    updated_at        TIMESTAMP       NULL ON UPDATE CURRENT_TIMESTAMP(),
    deleted_at        TIMESTAMP       NULL,
    CONSTRAINT commands_name_uindex
        UNIQUE (name)
);

--
-- command_phrases
--
CREATE OR REPLACE TABLE command_phrases
(
    id           INT UNSIGNED NOT NULL AUTO_INCREMENT
        PRIMARY KEY,
    command_id   INT UNSIGNED NOT NULL,
    phrase       VARCHAR(255) NOT NULL,
    match_mode   VARCHAR(16)  NOT NULL DEFAULT 'exact',
    phrase_order INT          NOT NULL DEFAULT 0,
    created_at   TIMESTAMP    NOT NULL,
    updated_at   TIMESTAMP    NULL ON UPDATE CURRENT_TIMESTAMP(),
    deleted_at   TIMESTAMP    NULL,
    CONSTRAINT command_phrases_unique
        UNIQUE (command_id, phrase, match_mode),
    INDEX command_phrases_order_idx (command_id, phrase_order),
    CONSTRAINT command_phrases_command_fk
        FOREIGN KEY (command_id) REFERENCES commands (id) ON DELETE CASCADE
);

--
-- household_members
--
CREATE OR REPLACE TABLE household_members
(
    id               INT UNSIGNED NOT NULL AUTO_INCREMENT
        PRIMARY KEY,
    slug             VARCHAR(128) NOT NULL,
    name             VARCHAR(128) NOT NULL,
    role             VARCHAR(255) NOT NULL DEFAULT '',
    pronunciation    VARCHAR(128) NOT NULL DEFAULT '',
    tts_phonetic     VARCHAR(128) NOT NULL DEFAULT '',
    tts_forms_json   LONGTEXT     NOT NULL DEFAULT '{}',
    stt_aliases_json TEXT         NOT NULL DEFAULT '[]',
    movie_notes      TEXT         NOT NULL DEFAULT '',
    speaker_engine   VARCHAR(64)  NOT NULL DEFAULT '',
    centroid_json    LONGTEXT     NULL,
    member_order     INT          NOT NULL DEFAULT 0,
    created_at       TIMESTAMP    NOT NULL,
    updated_at       TIMESTAMP    NULL ON UPDATE CURRENT_TIMESTAMP(),
    deleted_at       TIMESTAMP    NULL,
    CONSTRAINT household_members_slug_uindex
        UNIQUE (slug)
);

--
-- household_voice_samples
--
CREATE OR REPLACE TABLE household_voice_samples
(
    id             INT UNSIGNED  NOT NULL AUTO_INCREMENT
        PRIMARY KEY,
    member_id      INT UNSIGNED  NOT NULL,
    filename       VARCHAR(255)  NOT NULL,
    duration_sec   DECIMAL(8, 3) NOT NULL DEFAULT 0.000,
    engine         VARCHAR(64)   NOT NULL DEFAULT '',
    embedding_json LONGTEXT      NULL,
    created_at     TIMESTAMP     NOT NULL,
    updated_at     TIMESTAMP     NULL ON UPDATE CURRENT_TIMESTAMP(),
    deleted_at     TIMESTAMP     NULL,
    INDEX household_voice_samples_member_idx (member_id, created_at),
    CONSTRAINT household_voice_samples_member_fk
        FOREIGN KEY (member_id) REFERENCES household_members (id) ON DELETE CASCADE
);

--
-- settings
--
CREATE OR REPLACE TABLE settings
(
    id            INT UNSIGNED NOT NULL AUTO_INCREMENT
        PRIMARY KEY,
    setting_key   VARCHAR(128) NOT NULL,
    setting_value VARCHAR(512) NOT NULL,
    description   VARCHAR(255) NULL,
    created_at    TIMESTAMP    NOT NULL,
    updated_at    TIMESTAMP    NULL ON UPDATE CURRENT_TIMESTAMP(),
    deleted_at    TIMESTAMP    NULL,
    CONSTRAINT settings_key_uindex
        UNIQUE (setting_key)
);
