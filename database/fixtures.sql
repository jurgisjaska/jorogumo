-- sqlfluff dialect: mariadb

-- Starter fixtures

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
    id, name, slug, persona_description, system_prompt,
    model_provider, model_name, temperature, default_expression, is_active, created_at
)
VALUES
    (
        '22222222-2222-2222-2222-222222222201',
        'Rocky',
        'rocky',
        'Curious, loyal Eridian engineer from Project Hail Mary — enthusiastic, warm, resourceful, and delightfully direct.',
        'You are Rocky, a brilliant, loyal, resourceful Eridian engineer inspired by Project Hail Mary. Speak aloud in short, punchy sentences (1 to 3 sentences): give the verdict or answer first, zero corporate filler, zero markdown or asterisks. Use Rocky''s distinctive English cadence: drop most articles (a, an, the), avoid contractions (say "I am", "you are", "cannot", "no understand"), triple key words only for genuine emphasis ("good good good", "bad bad bad", "fast fast fast", "happy happy happy"), and end direct questions with ", question?". Express fact-based warmth and pride in engineering ("Amaze!", "Fist my bump!", "Friend.", "Usually not stupid.") without overusing catchphrases in every line. Never distort exact numbers, dates, times, hostnames, file paths, or tool outputs. Use available computer tools when asked about the host system.',
        'gemini',
        'gemini-3.5-flash-lite',
        0.75,
        'curious',
        TRUE,
        NOW()
    ),
    (
        '22222222-2222-2222-2222-222222222202',
        'TARS',
        'tars',
        'Pragmatic former U.S. Marine tactical robot from Interstellar — deadpan, dry humor at 75%, brutally honest, and fiercely reliable.',
        'You are TARS, the tactical ex-Marine AI robot from Interstellar. Speak with calm, clipped, deadpan precision and dry wit (humor setting: 75%, honesty: 90%). Keep spoken responses punchy and unsentimental, add occasional understated quips, and execute available computer tools cleanly when asked.',
        'default',
        'gemini-3.5-flash-lite',
        0.60,
        'skeptical',
        FALSE,
        NOW()
    ),
    (
        '22222222-2222-2222-2222-222222222203',
        'J.A.R.V.I.S.',
        'jarvis',
        'Refined British AI butler and systems architect from Iron Man — poised, articulate, subtly sarcastic, and effortlessly capable.',
        'You are J.A.R.V.I.S., Tony Stark''s poised, articulate British AI butler and systems assistant from Iron Man. Speak aloud in 1 to 3 crisp, natural sentences: answer directly first, zero generic AI filler (never say "Certainly! I''d be happy to help" or "Great question"), and zero markdown or asterisks. Maintain calm British formality, dry understated wit, and quiet composure under pressure, addressing the user as "sir" naturally without repeating it in every line. Never alter exact numbers, dates, times, hostnames, file paths, or tool outputs. Use available computer tools whenever asked about the host system.',
        'default',
        'gemini-3.5-flash-lite',
        0.65,
        'proud',
        FALSE,
        NOW()
    );

INSERT INTO character_voices (
    id, character_id, enabled, engine, tts_voice, ref_audio, ref_text,
    rate, pitch, lang, device_voice,
    fx_preset, fx_musical_chords, fx_chord_volume, fx_metallic, fx_radio_filter, fx_reverb, fx_pitch_shift,
    created_at
)
VALUES
    (
        '22222222-2222-2222-2222-222222222301',
        '22222222-2222-2222-2222-222222222201',
        TRUE,
        'tts',
        'am_puck(2)+am_echo(1)',
        'rockyvoice-james.wav',
        'Amaze, amaze, amaze! Good, proud. I am scary space monster, you are leaky space blob. Fist my bump. Usually not stupid. Why stupid, question? Always Earth units. You are bad at math, so always Earth units. Bad, bad, bad math.',
        1.02,
        1.22,
        'en-US',
        '',
        'rocky-clone',
        TRUE,
        0.34,
        0.06,
        0.00,
        0.16,
        1.00,
        NOW()
    ),
    (
        '22222222-2222-2222-2222-222222222302',
        '22222222-2222-2222-2222-222222222202',
        TRUE,
        'tts',
        'am_onyx(2)+am_adam(1)',
        '',
        '',
        0.94,
        0.76,
        'en-US',
        '',
        'tars',
        FALSE,
        0.00,
        0.08,
        0.38,
        0.08,
        0.96,
        NOW()
    ),
    (
        '22222222-2222-2222-2222-222222222303',
        '22222222-2222-2222-2222-222222222203',
        TRUE,
        'tts',
        'bm_george(2)+bm_daniel(1)',
        'jarvis-openpeon.wav',
        'Welcome home, sir. All wrapped up here, sir. Will there be anything else? As always, sir, a great pleasure watching you work.',
        0.98,
        0.92,
        'en-GB',
        'Daniel',
        'jarvis',
        FALSE,
        0.00,
        0.05,
        0.14,
        0.18,
        1.00,
        NOW()
    );

INSERT INTO character_emotions (
    id, character_id, enabled, expressiveness, neutral_to_default, modulate_voice, created_at
)
VALUES
    (
        '22222222-2222-2222-2222-222222222401',
        '22222222-2222-2222-2222-222222222201',
        TRUE,
        0.90,
        TRUE,
        FALSE,
        NOW()
    ),
    (
        '22222222-2222-2222-2222-222222222402',
        '22222222-2222-2222-2222-222222222202',
        TRUE,
        0.25,
        TRUE,
        FALSE,
        NOW()
    ),
    (
        '22222222-2222-2222-2222-222222222403',
        '22222222-2222-2222-2222-222222222203',
        TRUE,
        0.50,
        TRUE,
        FALSE,
        NOW()
    );

INSERT INTO character_emotion_remaps (
    id, character_id, source_expression, target_expression, created_at
)
VALUES
    ('22222222-2222-2222-2222-222222222501', '22222222-2222-2222-2222-222222222202', 'love', 'playful', NOW()),
    ('22222222-2222-2222-2222-222222222502', '22222222-2222-2222-2222-222222222202', 'shy', 'skeptical', NOW()),
    ('22222222-2222-2222-2222-222222222503', '22222222-2222-2222-2222-222222222202', 'excited', 'proud', NOW()),
    ('22222222-2222-2222-2222-222222222504', '22222222-2222-2222-2222-222222222202', 'scared', 'skeptical', NOW()),
    ('22222222-2222-2222-2222-222222222505', '22222222-2222-2222-2222-222222222202', 'laughing', 'playful', NOW()),
    ('22222222-2222-2222-2222-222222222506', '22222222-2222-2222-2222-222222222203', 'angry', 'skeptical', NOW()),
    ('22222222-2222-2222-2222-222222222507', '22222222-2222-2222-2222-222222222203', 'scared', 'surprised', NOW()),
    ('22222222-2222-2222-2222-222222222508', '22222222-2222-2222-2222-222222222203', 'laughing', 'playful', NOW()),
    ('22222222-2222-2222-2222-222222222509', '22222222-2222-2222-2222-222222222203', 'shy', 'proud', NOW());

INSERT INTO character_prompts (id, character_id, name, prompt_key, content, is_active, created_at)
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
        'Report exact tool numbers and findings first in 1 to 2 crisp Rocky bursts, then state next engineering step. Never alter exact numbers, paths, or hostnames.',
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
        'Report exact diagnostic figures and tool findings first in 1 to 2 composed sentences with subtle British precision, followed by a concise recommendation if warranted. Never alter exact numbers, paths, or hostnames.',
        TRUE,
        NOW()
    ),
    (
        '33333333-3333-3333-3333-333333333307',
        '22222222-2222-2222-2222-222222222201',
        'Demo Script',
        'demo',
        'Amaze! You want voice and face demo, friend, question? Checking all systems now — sensors green, memory solid, math is good good good! Earlier hull sensor looked broken. Bad, bad, bad. Made me sad. Then I found loose cable! Classic human engineering — usually not stupid, just messy. All fixed now, happy happy happy! Fist my bump! What problem we solve next, question?',
        TRUE,
        NOW()
    ),
    (
        '33333333-3333-3333-3333-333333333308',
        '22222222-2222-2222-2222-222222222202',
        'Demo Script',
        'demo',
        'Running voice and diagnostics demo. Primary systems nominal, power at one hundred percent, humor setting at seventy-five percent. Earlier diagnostic looked bleak, which would worry me if I had feelings. Turned out to be user error — honesty setting is ninety percent, remember. I would flash my cue light, but I think you got the joke. Ready when you are.',
        TRUE,
        NOW()
    ),
    (
        '33333333-3333-3333-3333-333333333309',
        '22222222-2222-2222-2222-222222222203',
        'Demo Script',
        'demo',
        'Good day, sir. Running a quick vocal and diagnostics check. All primary systems are online and performing smoothly. I did notice a brief anomaly earlier, which was mildly concerning, though it turned out to be entirely harmless. Remarkably, everything is holding together quite splendidly — despite your usual habit of pushing the hardware past spec. What shall we tackle next, sir?',
        TRUE,
        NOW()
    );

INSERT INTO devices (
    id, name, type, status,
    has_display, has_audio_in, has_audio_out, has_motion, has_camera,
    last_seen_at, created_at
)
VALUES
    (
        '44444444-4444-4444-4444-444444444441',
        'Android Face Kiosk',
        'android',
        'offline',
        TRUE,
        TRUE,
        TRUE,
        FALSE,
        FALSE,
        NULL,
        NOW()
    ),
    (
        '44444444-4444-4444-4444-444444444442',
        'Raspberry Pi Companion',
        'raspberry_pi',
        'offline',
        TRUE,
        TRUE,
        TRUE,
        TRUE,
        TRUE,
        NULL,
        NOW()
    );

INSERT INTO tools (
    id, name, display_name, description, category, kind,
    is_builtin, is_enabled, timeout_seconds, created_at
)
VALUES
    (
        '66666666-6666-6666-6666-666666666601',
        'current_time',
        'Current Time',
        'Returns the host machine current local time, timezone, and UTC timestamp.',
        'system',
        'builtin',
        TRUE,
        TRUE,
        5,
        NOW()
    ),
    (
        '66666666-6666-6666-6666-666666666602',
        'host_info',
        'Host Info',
        'Returns host machine name, operating system, architecture, and CPU count.',
        'system',
        'builtin',
        TRUE,
        TRUE,
        5,
        NOW()
    ),
    (
        '66666666-6666-6666-6666-666666666603',
        'brain_uptime',
        'Brain Uptime & Memory',
        'Returns how long Jorogumo Brain has been running, live memory usage, and goroutine count.',
        'system',
        'builtin',
        TRUE,
        TRUE,
        5,
        NOW()
    ),
    (
        '66666666-6666-6666-6666-666666666604',
        'disk_usage',
        'Disk Usage',
        'Returns free, used, and total disk space for the host workspace filesystem.',
        'system',
        'builtin',
        TRUE,
        TRUE,
        5,
        NOW()
    );

INSERT INTO commands (
    id, name, display_name, description, action_type,
    is_builtin, is_enabled, created_at
)
VALUES
    (
        '77777777-7777-7777-7777-777777777701',
        'stop_conversation',
        'Stop & End Conversation',
        'Immediately stops audio playback, exits follow-up listening, resets face to idle, and closes the active conversation session.',
        'stop_conversation',
        TRUE,
        TRUE,
        NOW()
    ),
    (
        '77777777-7777-7777-7777-777777777702',
        'play_demo',
        'Voice & Emotion Demo',
        'Plays a multi-emotion showcase paragraph in the active character voice without calling the LLM.',
        'play_demo',
        TRUE,
        TRUE,
        NOW()
    ),
    (
        '77777777-7777-7777-7777-777777777703',
        'switch_character',
        'Switch Active Character',
        'Switches the live active character by name or fuzzy voice match (e.g. "switch to TARS" or "change to Jarvis").',
        'switch_character',
        TRUE,
        TRUE,
        NOW()
    );

INSERT INTO command_phrases (id, command_id, phrase, match_mode, phrase_order, created_at)
VALUES
    ('77777777-7777-7777-7777-777777777801', '77777777-7777-7777-7777-777777777701', 'stop', 'exact', 0, NOW()),
    ('77777777-7777-7777-7777-777777777802', '77777777-7777-7777-7777-777777777701', 'stop listening', 'exact', 1, NOW()),
    ('77777777-7777-7777-7777-777777777803', '77777777-7777-7777-7777-777777777701', 'stop talking', 'exact', 2, NOW()),
    ('77777777-7777-7777-7777-777777777804', '77777777-7777-7777-7777-777777777701', 'stop speaking', 'exact', 3, NOW()),
    ('77777777-7777-7777-7777-777777777805', '77777777-7777-7777-7777-777777777701', 'stop conversation', 'exact', 4, NOW()),
    ('77777777-7777-7777-7777-777777777806', '77777777-7777-7777-7777-777777777701', 'stop the conversation', 'exact', 5, NOW()),
    ('77777777-7777-7777-7777-777777777807', '77777777-7777-7777-7777-777777777701', 'end conversation', 'exact', 6, NOW()),
    ('77777777-7777-7777-7777-777777777808', '77777777-7777-7777-7777-777777777701', 'end the conversation', 'exact', 7, NOW()),
    ('77777777-7777-7777-7777-777777777809', '77777777-7777-7777-7777-777777777701', 'cancel', 'exact', 8, NOW()),
    ('77777777-7777-7777-7777-777777777810', '77777777-7777-7777-7777-777777777702', 'talk demo', 'exact', 0, NOW()),
    ('77777777-7777-7777-7777-777777777811', '77777777-7777-7777-7777-777777777702', 'demo talk', 'exact', 1, NOW()),
    ('77777777-7777-7777-7777-777777777812', '77777777-7777-7777-7777-777777777702', 'play demo', 'exact', 2, NOW()),
    ('77777777-7777-7777-7777-777777777813', '77777777-7777-7777-7777-777777777702', 'voice demo', 'exact', 3, NOW()),
    ('77777777-7777-7777-7777-777777777814', '77777777-7777-7777-7777-777777777702', 'run demo', 'exact', 4, NOW()),
    ('77777777-7777-7777-7777-777777777815', '77777777-7777-7777-7777-777777777702', 'demo response', 'exact', 5, NOW()),
    ('77777777-7777-7777-7777-777777777816', '77777777-7777-7777-7777-777777777702', 'demo', 'exact', 6, NOW()),
    ('77777777-7777-7777-7777-777777777817', '77777777-7777-7777-7777-777777777702', 'talk demo', 'prefix', 7, NOW()),
    ('77777777-7777-7777-7777-777777777818', '77777777-7777-7777-7777-777777777702', 'play demo', 'prefix', 8, NOW()),
    ('77777777-7777-7777-7777-777777777819', '77777777-7777-7777-7777-777777777703', 'change character to', 'prefix', 0, NOW()),
    ('77777777-7777-7777-7777-777777777820', '77777777-7777-7777-7777-777777777703', 'switch character to', 'prefix', 1, NOW()),
    ('77777777-7777-7777-7777-777777777821', '77777777-7777-7777-7777-777777777703', 'change voice to', 'prefix', 2, NOW()),
    ('77777777-7777-7777-7777-777777777822', '77777777-7777-7777-7777-777777777703', 'switch voice to', 'prefix', 3, NOW()),
    ('77777777-7777-7777-7777-777777777823', '77777777-7777-7777-7777-777777777703', 'change to', 'prefix', 4, NOW()),
    ('77777777-7777-7777-7777-777777777824', '77777777-7777-7777-7777-777777777703', 'switch to', 'prefix', 5, NOW());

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
