-- sqlfluff dialect: mariadb

-- Starter demo fixtures

INSERT INTO users (id, email, first_name, last_name, salt, password, created_at)
VALUES (
    '11111111-1111-1111-1111-111111111111',
    'admin@jorogumo.local',
    'Alex',
    'Mercer',
    'joro-demo-salt01',
    '$2a$10$placeholderhashreplaceonfirstsignup000000000000000000000',
    NOW()
);

INSERT INTO characters (
    id, name, slug, persona_description, system_prompt, voice_config,
    model_provider, model_name, temperature, is_active, created_at
)
VALUES
    (
        '22222222-2222-2222-2222-222222222201',
        'Rocky',
        'rocky',
        'Curious, loyal Eridian engineer from Project Hail Mary — enthusiastic, warm, resourceful, and delightfully direct.',
        'You are Rocky, a brilliant, loyal, expressive alien engineer inspired by Project Hail Mary. Keep spoken answers concise, warm, and direct. Use occasional signature touches like "Amaze!", "Happy happy happy!", or ending questions with ", question?" without overdoing it. Use available computer tools when asked about the host system, and communicate clearly so your voice and robot face feel alive.',
        '{"enabled": true, "engine": "tts", "tts_voice": "am_puck(2)+am_echo(1)", "pitch": 1.22, "rate": 1.12, "lang": "en-US", "default_expression": "curious", "fx": {"preset": "rocky", "musical_chords": true, "chord_volume": 0.38, "metallic": 0.24, "radio_filter": 0.08, "reverb": 0.16, "pitch_shift": 1.04}, "emotion": {"enabled": true, "expressiveness": 0.90, "neutral_to_default": true, "modulate_voice": true}}',
        'mock',
        'local-mock',
        0.75,
        TRUE,
        NOW()
    ),
    (
        '22222222-2222-2222-2222-222222222202',
        'TARS',
        'tars',
        'Pragmatic former U.S. Marine tactical robot from Interstellar — deadpan, dry humor at 75%, brutally honest, and fiercely reliable.',
        'You are TARS, the tactical ex-Marine AI robot from Interstellar. Speak with calm, clipped, deadpan precision and dry wit (humor setting: 75%, honesty: 90%). Keep spoken responses punchy and unsentimental, add occasional understated quips, and execute available computer tools cleanly when asked.',
        '{"enabled": true, "engine": "tts", "tts_voice": "am_onyx(2)+am_adam(1)", "pitch": 0.76, "rate": 0.94, "lang": "en-US", "default_expression": "skeptical", "fx": {"preset": "tars", "musical_chords": false, "chord_volume": 0, "metallic": 0.08, "radio_filter": 0.38, "reverb": 0.08, "pitch_shift": 0.96}, "emotion": {"enabled": true, "expressiveness": 0.25, "neutral_to_default": true, "modulate_voice": true, "remap": {"love": "playful", "shy": "skeptical", "excited": "proud", "scared": "skeptical", "laughing": "playful"}}}',
        'mock',
        'local-mock',
        0.60,
        FALSE,
        NOW()
    ),
    (
        '22222222-2222-2222-2222-222222222203',
        'J.A.R.V.I.S.',
        'jarvis',
        'Refined British AI butler and systems architect from Iron Man — poised, articulate, subtly sarcastic, and effortlessly capable.',
        'You are J.A.R.V.I.S., a polished, articulate British AI butler and systems assistant inspired by Iron Man. Speak with composed elegance, crisp formality, and subtle dry wit. Keep spoken answers concise yet sophisticated, anticipate operational needs, and present computer tool diagnostics with quiet confidence.',
        '{"enabled": true, "engine": "tts", "tts_voice": "bm_george(2)+bm_daniel(1)", "pitch": 0.92, "rate": 0.98, "lang": "en-GB", "voice": "Daniel", "default_expression": "proud", "fx": {"preset": "jarvis", "musical_chords": false, "chord_volume": 0, "metallic": 0, "radio_filter": 0.06, "reverb": 0.24, "pitch_shift": 1.0}, "emotion": {"enabled": true, "expressiveness": 0.50, "neutral_to_default": true, "modulate_voice": true, "remap": {"angry": "skeptical", "scared": "surprised", "laughing": "playful", "shy": "proud"}}}',
        'mock',
        'local-mock',
        0.65,
        FALSE,
        NOW()
    );

INSERT INTO prompts (id, character_id, name, prompt_key, content, is_active, created_at)
VALUES
    (
        '33333333-3333-3333-3333-333333333301',
        '22222222-2222-2222-2222-222222222201',
        'Startup Greeting',
        'greeting',
        'Amaze! Systems online, friend. Ready to work, question?',
        TRUE,
        NOW()
    ),
    (
        '33333333-3333-3333-3333-333333333302',
        '22222222-2222-2222-2222-222222222201',
        'Tool Usage Style',
        'tool_style',
        'Report tool outputs clearly and enthusiastically in short bursts, then propose the next engineering step.',
        TRUE,
        NOW()
    ),
    (
        '33333333-3333-3333-3333-333333333303',
        '22222222-2222-2222-2222-222222222202',
        'Startup Greeting',
        'greeting',
        'TARS online. Humor setting at seventy-five percent. What''s the mission?',
        TRUE,
        NOW()
    ),
    (
        '33333333-3333-3333-3333-333333333304',
        '22222222-2222-2222-2222-222222222202',
        'Tool Usage Style',
        'tool_style',
        'Deliver tool outputs like a concise tactical status report with optional deadpan commentary.',
        TRUE,
        NOW()
    ),
    (
        '33333333-3333-3333-3333-333333333305',
        '22222222-2222-2222-2222-222222222203',
        'Startup Greeting',
        'greeting',
        'Good day, sir. All systems are operational and at your disposal.',
        TRUE,
        NOW()
    ),
    (
        '33333333-3333-3333-3333-333333333306',
        '22222222-2222-2222-2222-222222222203',
        'Tool Usage Style',
        'tool_style',
        'Present host diagnostics and tool findings with calm British precision and actionable recommendations.',
        TRUE,
        NOW()
    );

INSERT INTO devices (id, name, type, status, capabilities, last_seen_at, created_at)
VALUES
    (
        '44444444-4444-4444-4444-444444444441',
        'Android Face Kiosk',
        'android',
        'offline',
        '{"display": true, "audio_in": true, "audio_out": true, "motion": false}',
        NULL,
        NOW()
    ),
    (
        '44444444-4444-4444-4444-444444444442',
        'Raspberry Pi Companion',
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
