-- Same rule as person.ValidName: code point ranges, independent of the locale.
CREATE FUNCTION is_valid_name(name text) RETURNS boolean
LANGUAGE sql IMMUTABLE STRICT
RETURN name COLLATE "C" ~ '^[A-Za-z\u00C0-\u00D6\u00D8-\u00F6\u00F8-\u017F ''.-]{1,50}$';

-- Same list as person.Provinces.
CREATE TABLE provinces (
    name text PRIMARY KEY
);

INSERT INTO provinces (name) VALUES
    ('Adana'), ('Adıyaman'), ('Afyonkarahisar'), ('Ağrı'), ('Amasya'), ('Ankara'), ('Antalya'), ('Artvin'), ('Aydın'), ('Balıkesir'),
    ('Bilecik'), ('Bingöl'), ('Bitlis'), ('Bolu'), ('Burdur'), ('Bursa'), ('Çanakkale'), ('Çankırı'), ('Çorum'), ('Denizli'),
    ('Diyarbakır'), ('Edirne'), ('Elazığ'), ('Erzincan'), ('Erzurum'), ('Eskişehir'), ('Gaziantep'), ('Giresun'), ('Gümüşhane'), ('Hakkari'),
    ('Hatay'), ('Isparta'), ('Mersin'), ('İstanbul'), ('İzmir'), ('Kars'), ('Kastamonu'), ('Kayseri'), ('Kırklareli'), ('Kırşehir'),
    ('Kocaeli'), ('Konya'), ('Kütahya'), ('Malatya'), ('Manisa'), ('Kahramanmaraş'), ('Mardin'), ('Muğla'), ('Muş'), ('Nevşehir'),
    ('Niğde'), ('Ordu'), ('Rize'), ('Sakarya'), ('Samsun'), ('Siirt'), ('Sinop'), ('Sivas'), ('Tekirdağ'), ('Tokat'),
    ('Trabzon'), ('Tunceli'), ('Şanlıurfa'), ('Uşak'), ('Van'), ('Yozgat'), ('Zonguldak'), ('Aksaray'), ('Bayburt'), ('Karaman'),
    ('Kırıkkale'), ('Batman'), ('Şırnak'), ('Bartın'), ('Ardahan'), ('Iğdır'), ('Yalova'), ('Karabük'), ('Kilis'), ('Osmaniye'),
    ('Düzce');

CREATE TABLE people (
    id               bigint PRIMARY KEY,
    first_name       text NOT NULL CONSTRAINT people_first_name_valid CHECK (is_valid_name(first_name)),
    last_name        text NOT NULL CONSTRAINT people_last_name_valid CHECK (is_valid_name(last_name)),
    city             text NOT NULL REFERENCES provinces (name),
    email            text NOT NULL UNIQUE,
    phone            text NOT NULL UNIQUE,
    sms_permission   boolean NOT NULL,
    email_permission boolean NOT NULL,
    registered_at    timestamptz NOT NULL
);

CREATE TABLE cart_additions (
    id        bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    person_id bigint NOT NULL REFERENCES people (id) ON DELETE CASCADE,
    added_at  timestamptz NOT NULL
);
CREATE INDEX ON cart_additions (person_id, added_at);

CREATE TABLE orders (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    person_id   bigint NOT NULL REFERENCES people (id) ON DELETE CASCADE,
    ordered_at  timestamptz NOT NULL,
    total_kurus bigint NOT NULL CHECK (total_kurus > 0)
);
CREATE INDEX ON orders (person_id, ordered_at);
