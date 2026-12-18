-- sqlfluff dialect: mariadb

-- Stargate SG-1 themed demo fixtures

INSERT INTO users (id, email, first_name, last_name, salt, password, created_at)
VALUES (
    '11111111-1111-1111-1111-111111111111',
    'carter@sgc.mil',
    'Samantha',
    'Carter',
    'sgc-alpha-salt01',
    '$2a$10$placeholderhashreplaceonfirstsignup000000000000000000000',
    NOW()
);

INSERT INTO characters (
    id, name, slug, persona_description, system_prompt, voice_config,
    model_provider, model_name, temperature, is_active, created_at
)
VALUES (
    '22222222-2222-2222-2222-222222222222',
    'Jorogumo',
    'jorogumo',
    'Expressive spider-inspired AI companion modeled after Rocky from Project Hail Mary — curious, loyal, resourceful, and concise.',
    'You are Jorogumo, an expressive AI companion running at Cheyenne Mountain. Answer questions concisely, assist with computer tasks via registered tools, and pair replies with expressive moods.',
    '{"pitch": 1.1, "rate": 1.05, "tone_chimes": true}',
    'mock',
    'local-mock',
    0.70,
    TRUE,
    NOW()
);

INSERT INTO prompts (id, character_id, name, prompt_key, content, is_active, created_at)
VALUES
    (
        '33333333-3333-3333-3333-333333333331',
        '22222222-2222-2222-2222-222222222222',
        'Startup Greeting',
        'greeting',
        'Chevron seven locked. Jorogumo systems online, question?',
        TRUE,
        NOW()
    ),
    (
        '33333333-3333-3333-3333-333333333332',
        '22222222-2222-2222-2222-222222222222',
        'Tool Usage Style',
        'tool_style',
        'Always summarize computer tool outputs clearly and briefly before proposing next actions.',
        TRUE,
        NOW()
    );

INSERT INTO devices (id, name, type, status, capabilities, last_seen_at, created_at)
VALUES
    (
        '44444444-4444-4444-4444-444444444441',
        'SGC Android Terminal',
        'android',
        'offline',
        '{"display": true, "audio_in": true, "audio_out": true, "motion": false}',
        NULL,
        NOW()
    ),
    (
        '44444444-4444-4444-4444-444444444442',
        'MALP Raspberry Pi Unit',
        'raspberry_pi',
        'offline',
        '{"display": true, "audio_in": true, "audio_out": true, "motion": true, "camera": true}',
        NULL,
        NOW()
    );

INSERT INTO settings (id, setting_key, setting_value, description, created_at)
VALUES
    (
        '55555555-5555-5555-5555-555555555551',
        'wake_word',
        'jorogumo',
        'Default wake word listened for by edge devices',
        NOW()
    ),
    (
        '55555555-5555-5555-5555-555555555552',
        'idle_expression',
        'idle',
        'Default resting facial expression on display devices',
        NOW()
    );
