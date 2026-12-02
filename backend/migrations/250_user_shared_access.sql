CREATE TABLE user_shared_api_keys (
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    api_key_id BIGINT NOT NULL REFERENCES api_keys(id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, api_key_id)
);

CREATE INDEX idx_user_shared_api_keys_key ON user_shared_api_keys (api_key_id);

CREATE TABLE user_shared_account_groups (
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    group_id BIGINT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, group_id)
);

CREATE INDEX idx_user_shared_account_groups_group ON user_shared_account_groups (group_id);
