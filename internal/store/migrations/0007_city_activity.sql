-- 0007_city_activity.sql — город в гео, локальные сети Новосибирска.

ALTER TABLE ip_geo ADD COLUMN city TEXT;
ALTER TABLE ip_history ADD COLUMN city TEXT;

UPDATE ip_history SET
    country_code = 'local',
    country_name = 'Локальный',
    city = 'Новосибирск',
    latitude = 55.0084,
    longitude = 82.9357
 WHERE ip LIKE '10.54.%' OR ip LIKE '172.54.%';

UPDATE ip_geo SET
    country_code = 'local',
    country_name = 'Локальный',
    city = 'Новосибирск',
    latitude = 55.0084,
    longitude = 82.9357
 WHERE ip LIKE '10.54.%' OR ip LIKE '172.54.%';
