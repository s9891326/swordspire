// 讓訊息依送出順序交付。Trystero 把大訊息分塊傳送，同時送出的小訊息可能先到。

/** 為送出的訊息加上流水號。 */
export function numbered(): (text: string) => string {
  let last = 0;
  return (text) => `${++last}:${text}`;
}

/** 依流水號排好收到的訊息，輪到時交給 deliver；格式不符的訊息直接忽略。 */
export function ordered(deliver: (text: string) => void): (message: string) => void {
  const early = new Map<number, string>();
  let next = 1;
  return (message) => {
    const colon = message.indexOf(":");
    const id = Number(message.slice(0, colon));
    if (colon < 1 || !Number.isInteger(id) || id < next) return;
    early.set(id, message.slice(colon + 1));
    for (let text = early.get(next); text !== undefined; text = early.get(next)) {
      early.delete(next++);
      deliver(text);
    }
  };
}
