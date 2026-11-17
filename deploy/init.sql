CREATE USER content_app WITH PASSWORD 'content_local';
CREATE USER learning_app WITH PASSWORD 'learning_local';
CREATE DATABASE content OWNER content_app;
CREATE DATABASE learning OWNER learning_app;
REVOKE CONNECT ON DATABASE content FROM PUBLIC;
REVOKE CONNECT ON DATABASE learning FROM PUBLIC;
GRANT CONNECT ON DATABASE content TO content_app;
GRANT CONNECT ON DATABASE learning TO learning_app;
