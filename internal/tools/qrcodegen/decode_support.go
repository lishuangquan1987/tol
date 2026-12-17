package qrcode

// BlockGroup 描述一种尺寸的数据块分组（与编码器使用的 block 结构一致）。
type BlockGroup struct {
	NumBlocks        int
	NumCodewords     int
	NumDataCodewords int
}

// Layout 返回指定版本与纠错级别的分块布局（按编码器块顺序）。供二维码解码器复用。
func Layout(version int, level RecoveryLevel) ([]BlockGroup, bool) {
	for _, v := range versions {
		if v.version == version && v.level == level {
			out := make([]BlockGroup, 0, len(v.block))
			for _, b := range v.block {
				out = append(out, BlockGroup{NumBlocks: b.numBlocks, NumCodewords: b.numCodewords, NumDataCodewords: b.numDataCodewords})
			}
			return out, true
		}
	}
	return nil, false
}

// AlignmentCenters 返回某版本对齐图案的中心坐标数组（空表示该版本没有对齐图案）。
func AlignmentCenters(version int) []int {
	if version < 0 || version >= len(alignmentPatternCenter) {
		return nil
	}
	return append([]int(nil), alignmentPatternCenter[version]...)
}
