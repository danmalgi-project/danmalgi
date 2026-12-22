CREATE TABLE danmalgi.channel_messages (
    channel_id bigint,
    id bigint,
    content text,
    created_at timestamp,
    file text,
    status int,
    updated_at timestamp,
    user_id text,
    PRIMARY KEY (channel_id, id)
) WITH CLUSTERING ORDER BY (id DESC);

CREATE TABLE danmalgi.channel_read_cursors (
    user_id bigint,
    channel_id bigint,
    last_read_message_id bigint,
    updated_at timestamp,
    PRIMARY KEY (user_id, channel_id)
);
