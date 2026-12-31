package main

import "strings"

// The repository directory remains the primary key. Outfits with the same
// agent are separate profiles, including when they share a Chinese name.
var zhNames = map[string]string{
	"Alice": "爱丽丝", "Anby": "安比", "Anton": "安东", "Aria": "爱芮", "Astra": "耀嘉音", "Banyue": "般岳",
	"Belle": "铃", "Ben": "本", "Billy": "比利", "BillyStarlight": "星徽·比利", "Burnice": "柏妮思",
	"Caesar": "凯撒", "Cissia": "希希芙", "Claret": "克拉蕾", "Corin": "可琳", "Dialyn": "琉音",
	"Ellen": "艾莲", "Evelyn": "伊芙琳", "Grace": "格莉丝", "Harumasa": "浅羽悠真", "Hugo": "雨果",
	"Jane": "简", "JuFufu": "橘福福", "Koleda": "珂蕾妲", "Lighter": "莱特", "Lucia": "卢西娅",
	"Lucy": "露西", "Lycaon": "莱卡恩", "Manato": "狛野真斗", "Miyabi": "星见雅", "NangongYu": "南宫羽",
	"Nekomata": "猫又", "Nicole": "妮可", "Norma": "诺姆", "Orphie": "奥菲丝", "PanYinhu": "潘引壶",
	"Phoenix": "菲欧妮", "PhoenixDaydream": "菲欧妮 · Daydream", "PhoenixIllness": "菲欧妮 · Illness", "Piper": "派派", "Promeia": "普罗米娅", "Pulchra": "波可娜", "Pyrois": "佩洛伊斯", "Qingyi": "青衣",
	"Remielle": "蕾米埃尔", "Rina": "丽娜", "Roxy": "洛克茜", "Seed": "席德", "Seth": "赛斯",
	"Sigrid": "希格莉德", "Soldier0": "零号·安比", "Soldier11": "11号", "Soukaku": "苍角",
	"Sunbringer": "挽昼", "Robin": "知更鸟", "Sunna": "千夏", "Trigger": "扳机", "Velina": "维琳娜", "Vivian": "薇薇安", "Wise": "哲",
	"Yanagi": "月城柳", "YeShunguang": "叶瞬光", "Yidhari": "伊德海莉", "Yixuan": "仪玄", "Yuzuha": "柚叶",
	"Zhao": "照", "ZhuYuan": "朱鸢",
}
var variants = map[string]string{
	"Summer": "夏日", "Kfc": "联动", "Maid": "女仆", "Robot": "机械", "Campus": "校园",
	"Chandelier": "礼服", "Blossom": "花装", "TrailsOfInk": "墨韵", "Crane": "鹤", "Dawnlight": "晨光",
	"Cutie": "换装", "Leisure": "休闲", "Brilliance": "换装", "Sunlight": "换装", "White": "白衣",
	"Rapsody": "换装", "Discordant": "换装", "RobotDiscordant": "机械换装", "Jewel": "换装",
	"Moonlight": "换装", "Skies": "换装",
}

func displayName(name string) string {
	if n := zhNames[name]; n != "" {
		return n
	}
	// Only recognize explicit known suffixes. Do not guess a new profile
	// based on a substring of a different agent's name.
	for end, variant := range variants {
		if base, ok := strings.CutSuffix(name, end); ok && zhNames[base] != "" {
			return zhNames[base] + " · " + variant
		}
	}
	return name
}
func sectionKey(s string) string {
	return strings.ToLower(strings.NewReplacer(" ", "", "_", "", "-", "", "\t", "").Replace(s))
}

func (b binding) sectionKeys() []string {
	var keys []string
	add := func(text string) { keys = append(keys, sectionKey(text)) }
	a := b.Key.Agent
	aliases := []string{a}
	if n := zhNames[a]; n != "" {
		aliases = append(aliases, n)
	}
	for _, agent := range aliases {
		base := agent + b.Key.Part
		if b.Key.Group != "" {
			add(base + b.Key.Group + b.Key.Kind)
			add(base + b.Key.Kind)
		} else if b.Key.Kind == "ib" {
			add(base + "IB")
			for _, g := range b.Part.Labels {
				add(base + g)
				add(base + g + "IB")
			}
		} else {
			add(base + kindName(b.Key.Kind))
		}
	}
	return keys
}
