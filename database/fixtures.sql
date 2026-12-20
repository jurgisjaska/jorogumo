-- sqlfluff dialect: mariadb

-- Starter fixtures

INSERT INTO users (id, email, first_name, last_name, salt, password, created_at)
VALUES (
    1,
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
        1,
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
        2,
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
        3,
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
    character_id, enabled, engine, tts_voice, ref_audio, ref_text,
    rate, pitch, lang, device_voice,
    fx_preset, fx_musical_chords, fx_chord_volume, fx_metallic, fx_radio_filter, fx_reverb, fx_pitch_shift,
    created_at
)
VALUES
    (
        1,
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
        2,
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
        3,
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
    character_id, enabled, expressiveness, neutral_to_default, modulate_voice, created_at
)
VALUES
    (1, TRUE, 0.90, TRUE, FALSE, NOW()),
    (2, TRUE, 0.25, TRUE, FALSE, NOW()),
    (3, TRUE, 0.50, TRUE, FALSE, NOW());

INSERT INTO character_emotion_remaps (
    character_id, source_expression, target_expression, created_at
)
VALUES
    (2, 'love', 'playful', NOW()),
    (2, 'shy', 'skeptical', NOW()),
    (2, 'excited', 'proud', NOW()),
    (2, 'scared', 'skeptical', NOW()),
    (2, 'laughing', 'playful', NOW()),
    (3, 'angry', 'skeptical', NOW()),
    (3, 'scared', 'surprised', NOW()),
    (3, 'laughing', 'playful', NOW()),
    (3, 'shy', 'proud', NOW());

INSERT INTO character_prompts (character_id, name, prompt_key, content, is_active, created_at)
VALUES
    (
        1,
        'Startup Greeting',
        'greeting',
        'Amaze! Systems online, friend. Ready to work, question?',
        TRUE,
        NOW()
    ),
    (
        1,
        'Tool Usage Style',
        'tool_style',
        'Report exact tool numbers and findings first in 1 to 2 crisp Rocky bursts, then state next engineering step. Never alter exact numbers, paths, or hostnames.',
        TRUE,
        NOW()
    ),
    (
        2,
        'Startup Greeting',
        'greeting',
        'TARS online. Humor setting at seventy-five percent. What''s the mission?',
        TRUE,
        NOW()
    ),
    (
        2,
        'Tool Usage Style',
        'tool_style',
        'Deliver tool outputs like a concise tactical status report with optional deadpan commentary.',
        TRUE,
        NOW()
    ),
    (
        3,
        'Startup Greeting',
        'greeting',
        'Good day, sir. All systems are operational and at your disposal.',
        TRUE,
        NOW()
    ),
    (
        3,
        'Tool Usage Style',
        'tool_style',
        'Report exact diagnostic figures and tool findings first in 1 to 2 composed sentences with subtle British precision, followed by a concise recommendation if warranted. Never alter exact numbers, paths, or hostnames.',
        TRUE,
        NOW()
    ),
    (
        1,
        'Demo Script',
        'demo',
        'Amaze! You want voice and face demo, friend, question? Checking all systems now — sensors green, memory solid, math is good good good! Earlier hull sensor looked broken. Bad, bad, bad. Made me sad. Then I found loose cable! Classic human engineering — usually not stupid, just messy. All fixed now, happy happy happy! Fist my bump! What problem we solve next, question?',
        TRUE,
        NOW()
    ),
    (
        2,
        'Demo Script',
        'demo',
        'Running voice and diagnostics demo. Primary systems nominal, power at one hundred percent, humor setting at seventy-five percent. Earlier diagnostic looked bleak, which would worry me if I had feelings. Turned out to be user error — honesty setting is ninety percent, remember. I would flash my cue light, but I think you got the joke. Ready when you are.',
        TRUE,
        NOW()
    ),
    (
        3,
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
        1,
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
        2,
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
        1,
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
        2,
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
        3,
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
        4,
        'disk_usage',
        'Disk Usage',
        'Returns free, used, and total disk space for the host workspace filesystem.',
        'system',
        'builtin',
        TRUE,
        TRUE,
        5,
        NOW()
    ),
    (
        5,
        'character_info',
        'Character Info',
        'Returns concise info about the active character, a specific character by name or slug, or all available characters.',
        'character',
        'builtin',
        TRUE,
        TRUE,
        5,
        NOW()
    );

INSERT INTO tool_parameters (
    tool_id, param_name, param_type, description, is_required, default_value, param_order, created_at
)
VALUES
    (
        5,
        'character',
        'string',
        'Optional character name, slug, or ID. Leave empty for the active character, or pass "all" to list every character.',
        FALSE,
        '',
        0,
        NOW()
    );

INSERT INTO commands (
    id, name, display_name, description, action_type,
    is_builtin, is_enabled, created_at
)
VALUES
    (
        1,
        'stop_conversation',
        'Stop & End Conversation',
        'Immediately stops audio playback, exits follow-up listening, resets face to idle, and closes the active conversation session.',
        'stop_conversation',
        TRUE,
        TRUE,
        NOW()
    ),
    (
        2,
        'play_demo',
        'Voice & Emotion Demo',
        'Plays a multi-emotion showcase paragraph in the active character voice without calling the LLM.',
        'play_demo',
        TRUE,
        TRUE,
        NOW()
    ),
    (
        3,
        'switch_character',
        'Switch Active Character',
        'Switches the live active character by name or fuzzy voice match (e.g. "switch to TARS" or "change to Jarvis").',
        'switch_character',
        TRUE,
        TRUE,
        NOW()
    );

INSERT INTO command_phrases (command_id, phrase, match_mode, phrase_order, created_at)
VALUES
    (1, 'stop', 'exact', 0, NOW()),
    (1, 'stop listening', 'exact', 1, NOW()),
    (1, 'stop talking', 'exact', 2, NOW()),
    (1, 'stop speaking', 'exact', 3, NOW()),
    (1, 'stop conversation', 'exact', 4, NOW()),
    (1, 'stop the conversation', 'exact', 5, NOW()),
    (1, 'end conversation', 'exact', 6, NOW()),
    (1, 'end the conversation', 'exact', 7, NOW()),
    (1, 'cancel', 'exact', 8, NOW()),
    (2, 'talk demo', 'exact', 0, NOW()),
    (2, 'demo talk', 'exact', 1, NOW()),
    (2, 'play demo', 'exact', 2, NOW()),
    (2, 'voice demo', 'exact', 3, NOW()),
    (2, 'run demo', 'exact', 4, NOW()),
    (2, 'demo response', 'exact', 5, NOW()),
    (2, 'demo', 'exact', 6, NOW()),
    (2, 'talk demo', 'prefix', 7, NOW()),
    (2, 'play demo', 'prefix', 8, NOW()),
    (3, 'change character to', 'prefix', 0, NOW()),
    (3, 'switch character to', 'prefix', 1, NOW()),
    (3, 'change voice to', 'prefix', 2, NOW()),
    (3, 'switch voice to', 'prefix', 3, NOW()),
    (3, 'change back to', 'prefix', 4, NOW()),
    (3, 'switch back to', 'prefix', 5, NOW()),
    (3, 'change over to', 'prefix', 6, NOW()),
    (3, 'switch over to', 'prefix', 7, NOW()),
    (3, 'change to', 'prefix', 8, NOW()),
    (3, 'switch to', 'prefix', 9, NOW());

INSERT INTO household_members (
    id, slug, name, role, pronunciation, tts_phonetic,
    tts_forms_json, stt_aliases_json, movie_notes, member_order, created_at
)
VALUES
    (
        1,
        'jurgis',
        'Jurgis',
        'dad and creator/builder of Jorogumo',
        'YUR-gis',
        'Yur-giss',
        '{"jurgis":"Yur-giss","jurgi":"Yur-ghi"}',
        '["Jurgi","Yurgis","Yorgis","Jorgis","Gurgis"]',
        '',
        0,
        NOW()
    ),
    (
        2,
        'danute',
        'Danutė',
        'Jurgis''s wife and Ema''s mother',
        'da-NOO-teh',
        'Dah-noo-teh',
        '{"danutė":"Dah-noo-teh","danute":"Dah-noo-teh"}',
        '["Danute","Danuta","Danoote"]',
        '',
        1,
        NOW()
    ),
    (
        3,
        'ema',
        'Ema',
        'Jurgis and Danutė''s daughter',
        'EH-ma',
        'Emma',
        '{"ema":"Emma"}',
        '["Emma"]',
        '',
        2,
        NOW()
    );

INSERT INTO settings (setting_key, setting_value, description, created_at)
VALUES
    (
        'wake_word',
        'jorogumo',
        'Default wake word listened for by edge devices',
        NOW()
    ),
    (
        'idle_expression',
        'idle',
        'Default resting facial expression on display devices',
        NOW()
    );
