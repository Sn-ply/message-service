CREATE TABLE message_reads (
    conversation_id       UUID NOT NULL,
    user_id               UUID NOT NULL,
    last_read_message_id  UUID NOT NULL REFERENCES messages(id),
    read_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (conversation_id, user_id)
);
