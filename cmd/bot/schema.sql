-- Executed inside a transaction, with search_path=club2,public.
CREATE TABLE IF NOT EXISTS member (
 id bigint PRIMARY KEY CHECK(id>0), name text NOT NULL, phone text,
 role text NOT NULL DEFAULT 'guest' CHECK(role IN ('guest','staff','admin','owner','dj')),
 tier text NOT NULL DEFAULT 'base' CHECK(tier IN ('base','top','vip')),
 hookah int CHECK(hookah>=0), tea int CHECK(tea>=0), announcements boolean NOT NULL DEFAULT false, marketing boolean NOT NULL DEFAULT false,
 consent text, agreed timestamptz, registered timestamptz,
 fixed int NOT NULL DEFAULT 10000 CHECK(fixed>=0), per_item int NOT NULL DEFAULT 10000 CHECK(per_item>=0), per_tea int NOT NULL DEFAULT 2500 CHECK(per_tea>=0)
);
CREATE UNIQUE INDEX IF NOT EXISTS verified_phone ON member(phone) WHERE registered IS NOT NULL;
CREATE TABLE IF NOT EXISTS consent_log (
 member_id bigint NOT NULL, kind text NOT NULL, version text NOT NULL, at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS sessions (
 digest text PRIMARY KEY, uid bigint NOT NULL REFERENCES member, purpose text NOT NULL,
 expires timestamptz NOT NULL
);
CREATE TABLE IF NOT EXISTS audit (
 seq bigserial PRIMARY KEY, uid bigint NOT NULL, action text NOT NULL, data jsonb NOT NULL,
 at timestamptz NOT NULL DEFAULT now(), request_id text UNIQUE
);
CREATE TABLE IF NOT EXISTS settings (key text PRIMARY KEY, val text NOT NULL);
CREATE TABLE IF NOT EXISTS desks (
 id int PRIMARY KEY CHECK(id BETWEEN 1 AND 999), seats int NOT NULL CHECK(seats BETWEEN 1 AND 100),
 ps boolean NOT NULL, active boolean NOT NULL DEFAULT true
);
INSERT INTO desks(id,seats,ps) SELECT n,case when n=11 then 2 else 6 end,n<=3 FROM generate_series(1,11)n ON CONFLICT DO NOTHING;
CREATE TABLE IF NOT EXISTS bookings (
 id bigserial PRIMARY KEY, uid bigint NOT NULL REFERENCES member, desk int NOT NULL REFERENCES desks,
 guests int NOT NULL CHECK(guests>0), starts timestamptz NOT NULL, ends timestamptz NOT NULL,
 status text NOT NULL DEFAULT 'booked' CHECK(status IN ('booked','seated','cancelled','missed','finished')),
 CHECK(ends>starts)
);
CREATE INDEX IF NOT EXISTS reservations ON bookings(desk,starts) WHERE status IN ('booked','seated');
CREATE TABLE IF NOT EXISTS shifts (
 id bigserial PRIMARY KEY, day date NOT NULL, slot smallint NOT NULL CHECK(slot IN (1,2)),
 starts timestamptz NOT NULL, ends timestamptz NOT NULL, worker bigint REFERENCES member,
 swap_to bigint REFERENCES member, intro text NOT NULL DEFAULT '', photo text NOT NULL DEFAULT '',
 link text NOT NULL DEFAULT '', approved boolean NOT NULL DEFAULT false, post_id bigint,
 closed timestamptz, summary jsonb, fixed int, per_item int, per_tea int,
 UNIQUE(day,slot), CHECK(ends>starts)
);
CREATE TABLE IF NOT EXISTS visits (
 id bigserial PRIMARY KEY, uid bigint NOT NULL REFERENCES member, desk int NOT NULL REFERENCES desks,
 booking bigint UNIQUE REFERENCES bookings, started timestamptz NOT NULL DEFAULT now(), ended timestamptz,
 payment text CHECK(payment IN ('cash','card','transfer')), paid bigint, paid_shift bigint REFERENCES shifts,
 cashier bigint REFERENCES member
);
ALTER TABLE visits ADD COLUMN IF NOT EXISTS party bigint REFERENCES visits;
CREATE UNIQUE INDEX IF NOT EXISTS one_seat ON visits(uid) WHERE ended IS NULL;
CREATE TABLE IF NOT EXISTS orders (
 id bigserial PRIMARY KEY, visit bigint NOT NULL REFERENCES visits,
 created timestamptz NOT NULL DEFAULT now(), shift_id bigint NOT NULL REFERENCES shifts,
 item text NOT NULL CHECK(item IN ('hookah','tea','set')), tea text NOT NULL,
 hookah_price int NOT NULL, tea_price int NOT NULL, tier text NOT NULL, promo boolean NOT NULL,
 state text NOT NULL DEFAULT 'new' CHECK(state IN ('new','accepted','ready','served','cancelled')),
 worker bigint REFERENCES member, served_shift bigint REFERENCES shifts, reason text,
 CHECK(hookah_price>=0 AND tea_price>=0)
);
CREATE OR REPLACE VIEW priced AS
 WITH running AS (
 SELECT o.*,sum(case when promo and state<>'cancelled' then
 case item when 'hookah' then 1 when 'tea' then -1 else 0 end else 0 end)
 over(partition by visit,shift_id order by id) as balance FROM orders o
 ), credits AS (
 SELECT *,least(0,min(balance) over(partition by visit,shift_id order by id rows between unbounded preceding and 1 preceding)) as floor_before from running
 )
 SELECT *,CASE WHEN state='cancelled' THEN 0 ELSE hookah_price::bigint+
 CASE WHEN promo AND (item='set' OR (item='tea' AND balance>=floor_before)) THEN 0 ELSE tea_price END END AS total FROM credits;
CREATE TABLE IF NOT EXISTS ledger (
 id bigserial PRIMARY KEY, kind text NOT NULL CHECK(kind IN ('salary','purchase')),
 employee bigint NOT NULL REFERENCES member, label text NOT NULL, qty int NOT NULL CHECK(qty>0),
 amount int NOT NULL CHECK(amount>0), author bigint NOT NULL REFERENCES member, created timestamptz DEFAULT clock_timestamp() NOT NULL
);
CREATE OR REPLACE FUNCTION freeze_ledger() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='DELETE' OR clock_timestamp() >= OLD.created + interval '10 minutes'
 OR NEW.created<>OLD.created OR NEW.id<>OLD.id OR NEW.kind<>OLD.kind OR NEW.author<>OLD.author THEN
 RAISE EXCEPTION 'immutable ledger entry';
 END IF;
 RETURN NEW;
END $$;
DROP TRIGGER IF EXISTS immutable_ledger ON ledger;
CREATE TRIGGER immutable_ledger BEFORE UPDATE OR DELETE ON ledger FOR EACH ROW EXECUTE FUNCTION freeze_ledger();
CREATE TABLE IF NOT EXISTS supplies (
 id bigserial PRIMARY KEY, employee bigint NOT NULL REFERENCES member, label text NOT NULL,
 qty int NOT NULL CHECK(qty>0), created timestamptz NOT NULL DEFAULT now(), purchased bigint REFERENCES ledger
);
CREATE TABLE IF NOT EXISTS tracks (
 id bigserial PRIMARY KEY, uid bigint NOT NULL REFERENCES member, shift_id bigint NOT NULL REFERENCES shifts,
 title text NOT NULL, source text NOT NULL, file text, created timestamptz NOT NULL DEFAULT now(),
 state text NOT NULL DEFAULT 'queued' CHECK(state IN ('queued','playing','played','rejected','expired')),
 started timestamptz, rank bigint NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX IF NOT EXISTS single_play ON tracks(state) WHERE state='playing';
CREATE TABLE IF NOT EXISTS likes (track bigint REFERENCES tracks, uid bigint REFERENCES member, PRIMARY KEY(track,uid));
CREATE TABLE IF NOT EXISTS jobs (
 key text PRIMARY KEY, recipient bigint NOT NULL, body jsonb NOT NULL, state text NOT NULL DEFAULT 'pending',
 due timestamptz DEFAULT now(), claimed timestamptz, result bigint
);
CREATE TABLE IF NOT EXISTS reports (
 kind text NOT NULL, first_day date NOT NULL, last_day date NOT NULL, data jsonb NOT NULL, PRIMARY KEY(kind,first_day)
);
-- Split settlements book each receipt in the actual shift. The closed
-- visit still holds the price of each guest's own lines for their history.
CREATE TABLE IF NOT EXISTS instalments(
 bill bigint NOT NULL REFERENCES visits, seq int NOT NULL, parts int NOT NULL CHECK(parts BETWEEN 2 AND 100),
 amount bigint NOT NULL CHECK(amount>0), method text NOT NULL CHECK(method IN ('cash','card','transfer')),
 shift_id bigint NOT NULL REFERENCES shifts, cashier bigint NOT NULL REFERENCES member,
 paid_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY(bill,seq), CHECK(seq BETWEEN 1 AND parts)
);
CREATE OR REPLACE VIEW receipts AS
 SELECT paid_shift as shift_id,payment as method,paid as amount FROM visits v
 WHERE paid_shift is not null AND NOT EXISTS(select from instalments i where i.bill=coalesce(v.party,v.id))
 UNION ALL SELECT shift_id,method,amount FROM instalments;

CREATE OR REPLACE FUNCTION shift_totals(sid bigint) RETURNS jsonb
LANGUAGE sql STABLE AS $$
 SELECT jsonb_build_object(
 'paid',coalesce((select sum(amount) from receipts where shift_id=sid),0),
 'cash',coalesce((select sum(amount) from receipts where shift_id=sid and method='cash'),0),
 'card',coalesce((select sum(amount) from receipts where shift_id=sid and method='card'),0),
 'transfer',coalesce((select sum(amount) from receipts where shift_id=sid and method='transfer'),0),
 'bills',(select count(distinct coalesce(party,id)) from visits where paid_shift=sid),
 'cancelled',(select count(*) from orders where shift_id=sid and state='cancelled'),
 'hookahs',count(*) filter(where item in ('hookah','set')),
 'teas',count(*) filter(where item in ('tea','set')),
 'paid_teas',count(*) filter(where total>hookah_price and exists(select from visits where id=priced.visit and ended is not null)),
 'sets',count(*) filter(where item='set'),'served',count(*))
 FROM priced where served_shift=sid AND state='served'
$$;
CREATE OR REPLACE VIEW shift_report AS
 SELECT s.id,s.day,s.slot,s.starts,s.ends,s.worker,s.closed,
 case when s.summary is null then shift_totals(s.id) else s.summary ||
 jsonb_build_object('paid_teas',(select count(*) from priced p join visits v on v.id=p.visit
 where p.served_shift=s.id and p.state='served' and p.total>p.hookah_price and v.ended is not null)) end as totals,
 case when s.closed is null then m.fixed else s.fixed end base,
 case when s.closed is null then m.per_item else s.per_item end rate,
 case when s.closed is null then m.per_tea else s.per_tea end tea_rate
 FROM shifts s LEFT JOIN member m ON m.id=s.worker;
ALTER TABLE jobs ADD COLUMN IF NOT EXISTS fingerprint text;
CREATE TABLE IF NOT EXISTS oauth_requests(state text PRIMARY KEY,session text REFERENCES sessions(digest) ON DELETE CASCADE,verifier text,expires timestamptz);
CREATE TABLE IF NOT EXISTS yandex_login(session text PRIMARY KEY REFERENCES sessions(digest) ON DELETE CASCADE,login text NOT NULL);
ALTER TABLE member ADD COLUMN IF NOT EXISTS paused boolean NOT NULL DEFAULT false;
ALTER TABLE shifts ADD COLUMN IF NOT EXISTS revision bigint NOT NULL DEFAULT 0;
ALTER TABLE shifts ADD COLUMN IF NOT EXISTS confirmed_at timestamptz;
ALTER TABLE shifts ADD COLUMN IF NOT EXISTS swap_shift bigint REFERENCES shifts;
CREATE TABLE IF NOT EXISTS dj_lease (
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 session text NOT NULL REFERENCES sessions(digest) ON DELETE CASCADE,
 tab text NOT NULL, expires timestamptz NOT NULL
);

CREATE TABLE IF NOT EXISTS shift_photos (
    ref text PRIMARY KEY, owner bigint NOT NULL REFERENCES member,
    data bytea NOT NULL CHECK(octet_length(data) BETWEEN 1 AND 8388608)
);
ALTER TABLE shifts ADD COLUMN IF NOT EXISTS custom_post boolean NOT NULL DEFAULT false;
CREATE INDEX IF NOT EXISTS approved_posts ON shifts(worker, starts DESC) WHERE approved AND photo<>'' AND intro<>'';
-- Share a single resolution rule between preview and the scheduled sender.
-- A draft (including a deliberately disabled announcement) prevents auto-posting.
CREATE OR REPLACE VIEW shift_posts AS
SELECT s.id,s.worker,s.starts,
       case when untouched then coalesce(previous.photo,'') else s.photo end as photo,
       case when untouched then coalesce(previous.intro,'') else s.intro end as intro,
       case when untouched then coalesce(previous.link,'') else s.link end as link,
       (s.approved or (untouched and previous.id is not null)) as approved,
       (untouched and previous.id is not null) as inherited
FROM shifts s
CROSS JOIN LATERAL (select not s.custom_post and not s.approved and s.intro='' and s.photo='' and s.link='' as untouched) flags
LEFT JOIN LATERAL (
 select p.id,p.intro,p.photo,p.link from shifts p
 where p.worker=s.worker and p.starts<s.starts and p.approved and p.photo<>'' and p.intro<>''
 order by p.starts desc limit 1
) previous ON true;

-- Freeze the version queued for Telegram. Only successfully delivered versions
-- (or explicitly simulated deliveries in the demo) are visible in the calendar.
CREATE TABLE IF NOT EXISTS calendar_posts (
 shift_id bigint NOT NULL REFERENCES shifts ON DELETE CASCADE,
 revision bigint NOT NULL, fingerprint text NOT NULL,
 photo_key uuid NOT NULL UNIQUE DEFAULT gen_random_uuid(),
 author text NOT NULL, intro text NOT NULL, link text NOT NULL, photo text NOT NULL,
 published_at timestamptz,
 PRIMARY KEY (shift_id, fingerprint)
);
CREATE OR REPLACE VIEW published_posts AS
 SELECT DISTINCT ON (s.id) s.id, s.day, s.slot, s.worker, p.photo_key,
 p.author,p.intro,p.link,p.photo,p.published_at
 FROM calendar_posts p JOIN shifts s ON s.id=p.shift_id AND s.revision=p.revision
 JOIN member m ON m.id=s.worker AND m.registered IS NOT NULL
 WHERE p.published_at IS NOT NULL
 ORDER BY s.id,p.published_at DESC;

CREATE INDEX IF NOT EXISTS paid_history ON visits(uid, ended DESC) WHERE ended IS NOT NULL;
CREATE INDEX IF NOT EXISTS order_receipt ON orders(visit, shift_id, id);
ALTER TABLE bookings ADD COLUMN IF NOT EXISTS confirmed timestamptz DEFAULT now();
ALTER TABLE bookings ALTER COLUMN confirmed DROP DEFAULT;
ALTER TABLE visits ADD COLUMN IF NOT EXISTS parts int CHECK(parts between 1 and 100);
CREATE TABLE IF NOT EXISTS seating (
 id bigserial PRIMARY KEY, uid bigint UNIQUE NOT NULL REFERENCES member,
 desk int NOT NULL REFERENCES desks, shared boolean NOT NULL, expires timestamptz NOT NULL
);
CREATE TABLE IF NOT EXISTS table_hint (
 uid bigint PRIMARY KEY, desk int NOT NULL REFERENCES desks, expires timestamptz NOT NULL
);
CREATE TABLE IF NOT EXISTS order_batch (
 line bigint PRIMARY KEY REFERENCES orders, batch bigint NOT NULL REFERENCES orders
);
CREATE INDEX IF NOT EXISTS batch_lines ON order_batch(batch);

-- A fresh 18+ acknowledgment must precede each consent, including rejoining.
CREATE TABLE IF NOT EXISTS registration_steps (
 uid bigint PRIMARY KEY, version text NOT NULL, expires timestamptz NOT NULL
);

ALTER TABLE tracks ADD COLUMN IF NOT EXISTS position_ms int NOT NULL DEFAULT 0;
CREATE INDEX IF NOT EXISTS music_files ON tracks(file) WHERE file IS NOT NULL;
CREATE OR REPLACE VIEW music_rating AS
 SELECT t.file,count(distinct l.uid) as votes,max(t.started) as recent,max(t.id) as last_id
 FROM tracks t left join likes l on l.track=t.id
 WHERE t.file is not null AND t.state IN ('played','queued','playing')
 GROUP BY t.file;

-- Accepted handovers preserve the outgoing employee's rates and served lines.
CREATE TABLE IF NOT EXISTS handovers(
 id bigserial PRIMARY KEY, shift_id bigint NOT NULL REFERENCES shifts, revision bigint NOT NULL,
 outgoing bigint REFERENCES member, incoming bigint NOT NULL REFERENCES member,
 requested_by bigint NOT NULL REFERENCES member, requested timestamptz NOT NULL DEFAULT now(),
 accepted timestamptz, cancelled timestamptz, fixed int, per_item int, per_tea int,
 CHECK(outgoing<>incoming), CHECK(accepted is null or cancelled is null)
);
CREATE UNIQUE INDEX IF NOT EXISTS one_handover ON handovers(shift_id)
 WHERE accepted IS NULL AND cancelled IS NULL;
CREATE TABLE IF NOT EXISTS served_before_transfer(
 line bigint PRIMARY KEY REFERENCES orders, handover bigint NOT NULL REFERENCES handovers
);
CREATE OR REPLACE VIEW payroll AS
 WITH segments as (
 select h.shift_id,h.id as handover,h.outgoing as worker,h.fixed,h.per_item,h.per_tea
 from handovers h where h.accepted is not null and h.outgoing is not null
 union all
 select s.id,null,s.worker,
 case when exists(select from handovers h where h.shift_id=s.id and h.accepted is not null and h.outgoing is not null)
 then 0 else coalesce(s.fixed,m.fixed) end,
 coalesce(s.per_item,m.per_item),coalesce(s.per_tea,m.per_tea)
 from shifts s join member m on m.id=s.worker
 ), items as (
 select p.served_shift as shift_id,b.handover,
 count(*) filter(where p.item in ('hookah','set')) as hookahs,
 count(*) filter(where p.total>p.hookah_price and v.ended is not null) as teas
 from priced p join visits v on v.id=p.visit left join served_before_transfer b on b.line=p.id
 where p.state='served' group by p.served_shift,b.handover
 )
 select s.id,s.day,s.slot,s.starts,s.closed,x.worker,
 sum(coalesce(i.hookahs,0))::bigint as hookahs,sum(coalesce(i.teas,0))::bigint as paid_teas,
 sum(x.fixed + x.per_item*coalesce(i.hookahs,0)+ x.per_tea*coalesce(i.teas,0))::bigint as earned
 from segments x join shifts s on s.id=x.shift_id
 left join items i on i.shift_id=s.id and i.handover is not distinct from x.handover
 group by s.id,x.worker;

ALTER TABLE bookings ADD COLUMN IF NOT EXISTS retry_at timestamptz;
ALTER TABLE bookings ADD COLUMN IF NOT EXISTS attempts int NOT NULL DEFAULT 0;
ALTER TABLE bookings ADD COLUMN IF NOT EXISTS comment text NOT NULL DEFAULT '' CHECK (char_length(comment)<=300);
-- Cancel queued call tasks and reminders immediately on every transition,
-- including rescheduling, cancellation, no-show and withdrawal.
CREATE OR REPLACE FUNCTION cancel_booking_jobs() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.confirmed IS NOT NULL OR NEW.status<>'booked' THEN
  NEW.retry_at:=null;
  UPDATE jobs SET state='cancelled',body='{}' WHERE state='pending' AND
  (key LIKE 'booking:'||NEW.id||':%' OR
  (NEW.status<>'booked' AND key IN ('remind:'||NEW.id,'booking-decision:'||NEW.id)));
 END IF;
 RETURN NEW;
END $$;
DROP TRIGGER IF EXISTS booking_jobs ON bookings;
CREATE TRIGGER booking_jobs BEFORE UPDATE OF confirmed,status ON bookings FOR EACH ROW EXECUTE FUNCTION cancel_booking_jobs();

CREATE TABLE IF NOT EXISTS offers (
 id bigserial PRIMARY KEY, vip bigint REFERENCES member,
 first_day date NOT NULL, last_day date NOT NULL CHECK(last_day>=first_day),
 hookah int NOT NULL CHECK(hookah>=0), tea int NOT NULL CHECK(tea>=0),
 author bigint NOT NULL REFERENCES member, cancelled timestamptz
);
CREATE INDEX IF NOT EXISTS active_offers ON offers(vip,first_day,last_day) WHERE cancelled IS NULL;
