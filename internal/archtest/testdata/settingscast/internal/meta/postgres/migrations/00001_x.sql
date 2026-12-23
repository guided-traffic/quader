UPDATE repositories SET days = (config -> 'maven' ->> 'migration')::int;
