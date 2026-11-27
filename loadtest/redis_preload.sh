 docker compose exec -T postgres psql -U postgres -d brevity -tAc   "SELECT 'SETEX url:' || short_code || ' 86400 ' || long_url FROM urls WHERE short_code LIKE 'seed%';"   | docker compose exec -T redis redis-cli -a 'cat1sSl33p1ng0namaT' --pipe

docker compose exec -T redis redis-cli -a 'cat1sSl33p1ng0namaT' DBSIZE
docker compose exec -T redis redis-cli -a 'cat1sSl33p1ng0namaT' GET url:seed000001
docker compose exec -T redis redis-cli -a 'cat1sSl33p1ng0namaT' TTL url:seed000001
