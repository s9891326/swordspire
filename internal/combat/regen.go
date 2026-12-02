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
	f.spProgress += rate + f.SPRegenBonus
	f.SP += f.spProgress / spRegenPeriod
	f.spProgress %= spRegenPeriod
	if f.SP >= f.MaxSP {
		f.SP, f.spProgress = f.MaxSP, 0
	}
}
