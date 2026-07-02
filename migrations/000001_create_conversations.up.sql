CREATE TABLE conversations (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    participant_one_id  UUID NOT NULL,
    participant_two_id  UUID NOT NULL,
    last_message_id     UUID,
    last_message_at     TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- A table-level UNIQUE constraint can't reference expressions directly, and Postgres
-- won't let an expression-based unique index be promoted to a named constraint via
-- ADD CONSTRAINT ... USING INDEX either (that path only accepts plain-column indexes).
-- So this stays a plain unique index — FindOrCreate targets it directly via
-- ON CONFLICT (LEAST(...), GREATEST(...)) rather than ON CONFLICT ON CONSTRAINT.
CREATE UNIQUE INDEX unique_participants_idx ON conversations (
    LEAST(participant_one_id::text, participant_two_id::text),
    GREATEST(participant_one_id::text, participant_two_id::text)
);

CREATE INDEX idx_conversations_participant_one ON conversations(participant_one_id);
CREATE INDEX idx_conversations_participant_two ON conversations(participant_two_id);
