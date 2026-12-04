package combat

// spRegenPeriod 是每秒 SP 回復量與格擋消耗量對應的 tick 數。
const spRegenPeriod = 10

// regen 回復一個 tick 的 SP。不足 1 點的部分累積到之後的 tick；SP 全滿時不累積。
func (b *Battle) regen(f *fighter) {
	if f.Phase == PhaseDefeated {
		return
	}
	rate := b.rules.SPRegenBusy
	if f.Phase == PhaseReady {
		rate = b.rules.SPRegenIdle
	}
	// 以百分之一為單位累積，百分比加成才不會被捨去。
	f.spProgress += (rate + f.SPRegenBonus) * (100 + f.SPRegenPct)
	f.SP += f.spProgress / (spRegenPeriod * 100)
	f.spProgress %= spRegenPeriod * 100
	if f.SP >= f.MaxSP {
		f.SP, f.spProgress = f.MaxSP, 0
	}
}
