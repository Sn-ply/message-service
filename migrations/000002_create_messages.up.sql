CREATE TABLE messages (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    conversation_id UUID NOT NULL REFERENCES conversations(id),
    sender_id       UUID NOT NULL,
    content         TEXT,
    media_url       TEXT,
    type            VARCHAR(20) NOT NULL DEFAULT 'text', -- text | image
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at      TIMESTAMPTZ
);

CREATE INDEX idx_messages_conversation_id ON messages(conversation_id, created_at DESC);
