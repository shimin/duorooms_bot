package main

import (
	"database/sql"
	"fmt"
)

// Called under the same transaction lock as seating, reservations and sales.
// An existing visit (including its original prices and unpaid items) still
// belongs to the cashier. Only reservations without a seated guest are released.
func withdrawMembership(tx *sql.Tx, id int64) (string, error) {
	for _, q := range []string{
		`insert into consent_log(member_id,kind,version,at)
   select id,'withdraw',coalesce(consent,''),now() from member
   where id=$1 and (registered is not null or consent is not null)`,
		`update member set phone=null,registered=null,consent=null,agreed=null,
   marketing=false,announcements=false,name='Гость',tier='base',hookah=null,tea=null where id=$1`,
		"update offers set cancelled=now() where vip=$1 and cancelled is null",
		"delete from sessions where uid=$1",
		"delete from registration_steps where uid=$1",
		"delete from table_hint where uid=$1",
		`update jobs j set state='cancelled',body='{}' where state in ('pending','sending') and (
    recipient=$1
    or (j.key like 'seat:%' and exists(select from seating where uid=$1 and id::text=split_part(j.key,':',2)))
    or (j.key like 'booking:%' and exists(select from bookings where uid=$1 and status='booked' and id::text=split_part(j.key,':',2))))`,
		"delete from seating where uid=$1",
		"update bookings set comment='' where uid=$1 and comment<>''",
	} {
		if _, err := tx.Exec(q, id); err != nil {
			return "", err
		}
	}
	res, err := tx.Exec("update bookings set status='cancelled' where uid=$1 and status='booked'", id)
	if err != nil {
		return "", err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return "", err
	}
	msg := "Согласие отозвано. Членство остановлено. Телефон удалён, рассылки отключены, вход на всех устройствах закрыт."
	if n > 0 {
		msg += fmt.Sprintf("\nОтменено броней без посадки — %d.", n)
	}
	return msg + "\nДля повторной регистрации откройте главное меню и заново подтвердите возраст, согласие и телефон. Начальная категория — «Клиент».", nil
}
