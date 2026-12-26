package main

import "database/sql"

// Serialized by perform. A bill belongs to its first visit. After the first
// receipt the group, lines and number of parts are frozen until settlement.
func settle(tx *sql.Tx, u User, b Action, shift int64) error {
	if b.Value != "cash" && b.Value != "card" && b.Value != "transfer" {
		return denied
	}
	if b.Qty == 0 {
		b.Qty = 1
	}
	if b.Qty < 1 || b.Qty > 100 {
		return denied
	}
	var total, received int64
	var count, parts, seq int
	err := tx.QueryRow(`select count(*),coalesce(sum((select sum(total) from priced where visit=v.id)),0)
 from visits v where v.ended is null and coalesce(v.party,v.id)=$1
 and not exists(select from orders o join visits g on g.id=o.visit where coalesce(g.party,g.id)=$1
 and o.state not in ('served','cancelled'))`, b.ID).Scan(&count, &total)
	if err != nil {
		return err
	}
	if count == 0 {
		return problem("Сначала подайте или отмените оставшиеся позиции и проверьте номер счёта")
	}
	if b.Amount == nil && (count > 1 || b.Op == "payPart") {
		return denied
	}
	if b.Amount != nil && int64(*b.Amount) != total {
		return problem("Сумма изменилась. Проверьте счёт ещё раз")
	}
	if err = tx.QueryRow(`select count(*),coalesce(max(parts),0),coalesce(sum(amount),0) from instalments where bill=$1`, b.ID).Scan(&seq, &parts, &received); err != nil {
		return err
	}
	var method any = b.Value
	if b.Op == "payPart" {
		if b.Qty < 2 || int64(b.Qty) > total || b.Revision != int64(seq) || (parts != 0 && parts != b.Qty) || seq >= b.Qty {
			return problem("Доли изменились. Обновите зал и сверьте остаток")
		}
		amount := total / int64(b.Qty)
		if int64(seq) < total%int64(b.Qty) {
			amount++
		}
		if err = exec(tx, "insert into instalments(bill,seq,parts,amount,method,shift_id,cashier) values($1,$2,$3,$4,$5,$6,$7)", b.ID, seq+1, b.Qty, amount, b.Value, shift, u.ID); err != nil {
			return err
		}
		if seq+1 < b.Qty {
			return nil
		}
		if received+amount != total {
			return denied
		}
		var mixed bool
		if err = tx.QueryRow("select exists(select from instalments where bill=$1 and method<>$2)", b.ID, b.Value).Scan(&mixed); err != nil {
			return err
		}
		if mixed {
			method = nil
		}
	} else if seq != 0 {
		return problem("Расчёт уже начат. Примите оставшиеся доли отдельно")
	}
	if err = exec(tx, `update visits v set ended=now(),paid_shift=$2,payment=$3,cashier=$4,parts=$5,
 paid=(select coalesce(sum(total),0) from priced where visit=v.id)
 where coalesce(v.party,v.id)=$1 and ended is null`, b.ID, shift, method, u.ID, b.Qty); err != nil {
		return err
	}
	_, err = tx.Exec("update bookings set status='finished' where id in(select booking from visits where coalesce(party,id)=$1)", b.ID)
	return err
}
