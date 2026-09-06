# Linux Deployment

This package is a Go backend binary with the admin frontend embedded inside it.

## Run

1. Put `.env` in the same directory as `novel-admin`.
2. Start the service:

```sh
chmod +x ./novel-admin ./start.sh
./start.sh
```

3. Verify the local process first:

```sh
curl -I http://127.0.0.1:8081/
curl -I http://127.0.0.1:8081/login
```

Both paths should return `200 OK`.

## Nginx

Use `nginx.embedded.conf.example` and proxy the whole site to `http://127.0.0.1:8081`.

Important:

- Do not deploy this package as a static website root.
- Do not use `try_files $uri $uri/ ./;`.
- Do not proxy only `/admin`; the embedded frontend is served from `/`.

## API paths

- Admin frontend: `/`
- Login page: `/login`
- Admin API: `/admin/...`
