ALTER TABLE user_settings ADD COLUMN hidden_dashboard_sections TEXT[] NOT NULL DEFAULT '{}';
