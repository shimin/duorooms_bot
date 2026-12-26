create table roles
(
    id bigint PRIMARY KEY,
    name text NOT NULL
);

INSERT INTO roles (id, name) VALUES (0, 'default');
INSERT INTO roles (id, name) VALUES (1, 'admin');
INSERT INTO roles (id, name) VALUES (2, 'premium');
INSERT INTO roles (id, name) VALUES (3, 'vip');

create table users
(
    id bigint PRIMARY KEY,

    created_at bigint NOT NULL,
    updated_at bigint NOT NULL,

    first_name text NOT NULL,
    last_name text NOT NULL,
    username text NOT NULL,

    lang_code varchar(10) NOT NULL,
    role_id bigint DEFAULT 0,
    is_premium boolean NOT NULL,
    is_bot boolean NOT NULL,

    invited_by_user_id bigint,

    FOREIGN KEY (invited_by_user_id) REFERENCES users (id),
    FOREIGN KEY (role_id) REFERENCES roles (id)
);

create table chats
(
    id bigint PRIMARY KEY,

    created_at bigint NOT NULL,

    type varchar(100) NOT NULL,
    title text NOT NULL,
    description text NOT NULL,

    owner_user_id bigint NOT NULL,

    FOREIGN KEY (owner_user_id) REFERENCES users (id)
);

create table chat_events
(
    id bigserial PRIMARY KEY,

    date bigint NOT NULL,

    chat_id bigint NOT NULL,
    user_id bigint,

    type varchar(255) NOT NULL,

    FOREIGN KEY (chat_id) REFERENCES chats (id),
    FOREIGN KEY (user_id) REFERENCES users (id)
);

create table chat_updates
(
    id bigint PRIMARY KEY,

    date bigint NOT NULL,

    chat_id bigint NOT NULL,
    user_id bigint NOT NULL,

    update json NOT NULL,

    message_text text NOT NULL,

    FOREIGN KEY (chat_id) REFERENCES chats (id),
    FOREIGN KEY (user_id) REFERENCES users (id)
);

create table referral_links
(
    id bigserial PRIMARY KEY,

    created_at bigint NOT NULL,
    expired_at bigint NOT NULL,

    user_id bigint NOT NULL,

    token text NOT NULL,

    FOREIGN KEY (user_id) REFERENCES users (id)
);
