package imghash

// ThinUniform 从 0..n-1 尽量均匀取 budget 个索引，首尾必取（固定间隔取样会两头漏帧）。
// n<=budget 全取；budget==1 收敛到首个索引，公式永不除零。
func ThinUniform(n, budget int) []int {
	if n <= 0 || budget <= 0 {
		return []int{}
	}
	if budget == 1 {
		return []int{0}
	}
	if n <= budget {
		idx := make([]int, n)
		for i := range idx {
			idx[i] = i
		}
		return idx
	}
	idx := make([]int, budget)
	for i := range idx {
		idx[i] = i * (n - 1) / (budget - 1)
	}
	return idx
}
