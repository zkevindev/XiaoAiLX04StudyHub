package store

import (
	"time"
)

type Story struct {
	ID        int64  `json:"id"`
	Category  string `json:"category"` // bedtime | idiom | science | custom
	Title     string `json:"title"`
	Content   string `json:"content"`
	Moral     string `json:"moral"`
	IsAI      bool   `json:"is_ai"`
	CreatedAt string `json:"created_at"`
}

func (s *Store) MigrateStories() error {
	schema := `
CREATE TABLE IF NOT EXISTS stories (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    category   TEXT NOT NULL DEFAULT 'bedtime',
    title      TEXT NOT NULL,
    content    TEXT NOT NULL,
    moral      TEXT NOT NULL DEFAULT '',
    is_ai      INTEGER NOT NULL DEFAULT 0,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);
`
	if _, err := s.db.Exec(schema); err != nil {
		return err
	}

	var cnt int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM stories`).Scan(&cnt); err == nil && cnt == 0 {
		seeds := []struct{ cat, title, content, moral string }{
			{
				"bedtime", "月亮上的小兔子",
				"夜晚悄悄来了，银白色的月亮像一条弯弯的小船挂在天上。月亮上住着一只叫棉棉的小白兔，它有一张软乎乎的云朵小床。\n每天天黑以后，棉棉就会提着一盏暖黄色的小灯笼，去给地球上准备睡觉的小朋友数星星。一颗、两颗、三颗，每一颗星星都在眨着眼睛说晚安。\n突然，一颗害羞的小星星躲进了云朵后面。棉棉轻轻吹了一口气，把云朵吹成一条暖暖的小被子，盖在小星星身上。\n风儿变轻了，虫儿也安静了。棉棉打了一个大大的哈欠，钻进云朵小床，轻轻闭上眼睛。现在，聪明的小朋友也可以安心进入甜甜的梦乡啦。",
				"夜深了，安心入睡，明天会更有精神。",
			},
			{
				"bedtime", "爱数星星的小熊",
				"森林边的小木屋里住着一只圆滚滚的小熊，叫团团。每天晚饭后，团团最喜欢趴在窗台上数天上的星星。\n可是星星太多了，团团每次数到二十就打起瞌睡。熊妈妈端来一杯温热的蜂蜜牛奶，笑着说：星星不会跑掉的，它们每天晚上都会在这里陪着你。\n团团喝完牛奶，刷干净小白牙，钻进散发着阳光味道的被窝。熊妈妈轻轻拍着它的背，哼起了温柔的摇篮曲。\n窗外的星星亮晶晶的，好像也在对团团说：晚安，明天见！",
				"养成按时刷牙、早睡早起的好习惯。",
			},
			{
				"bedtime", "云朵棉花糖工厂",
				"在很高很高的蓝天上，有一座看不见的云朵棉花糖工厂。工厂里的小精灵每天都在忙着把阳光、清风和甜甜的露水搅在一起。\n清晨的时候，他们做出白白的云朵，像小绵羊一样在天空散步。傍晚的时候，他们给云朵涂上橘子味的晚霞，让回家的路变得暖洋洋的。\n到了晚上，小精灵们把最柔软的一朵云飘到小朋友的窗前，变成一个温柔的好梦，悄悄放进枕头里。\n闭上眼睛听一听，说不定今晚你也会梦到甜甜的云朵哦。",
				"带着好奇和好心情入睡，梦里也会很精彩。",
			},
			{
				"idiom", "守株待兔",
				"从前宋国有个农夫，每天都在田里干活。有一天，他正在耕地，忽然看见一只受惊的野兔飞快地跑过来，一头撞在田边的树桩上，晕倒了。\n农夫开心极了，白白捡到一只肥兔子，回家美美地吃了一顿。他心里想：原来不用辛苦种地，只要守在树桩旁边就能捡到兔子呀！\n从那天起，农夫再也不去翻土、浇水、除草了，整天坐在树桩旁边傻傻地等。一天过去了，一个月过去了，野兔再也没有出现。\n到了秋天，别人的田里金黄一片，农夫的田里却长满了杂草，什么也没收获。",
				"不能总想着靠运气不劳而获，踏实努力才会有收获。",
			},
			{
				"idiom", "亡羊补牢",
				"从前有个人养了一群可爱的小羊。有一天早上，他去放羊，突然发现少了一只。仔细一看，原来羊圈破了一个大洞，夜里狼从洞里钻进来叼走了一只羊。\n邻居好心劝他说：赶紧把羊圈修好吧！可他摇摇头说：羊都已经丢了，还修羊圈有什么用呢？\n结果第二天早上，他又发现少了一只羊，因为狼又从那个破洞钻进来了。这时他才后悔极了，赶紧找来木板和钉子，把羊圈修得结结实实。\n从那以后，他的羊再也没有丢过一只。",
				"发现错误马上改正，什么时候都不算晚。",
			},
			{
				"idiom", "狐假虎威",
				"大森林里，一只饥饿的老虎抓住了一只小狐狸。眼看就要被吃掉了，机灵的狐狸眼珠一转，大声说：你敢吃我？我是老天派来当百兽之王的！\n老虎半信半疑。狐狸神气地说：不信你跟在我后面走一圈，看看森林里的动物怕不怕我。\n于是狐狸大摇大摆走在前面，老虎紧紧跟在后面。野猪、小鹿和兔子一看到狐狸身后凶猛的老虎，吓得撒腿就跑。\n老虎以为大家真的怕狐狸，只好放了它。其实小动物们怕的根本不是狐狸，而是它身后的老虎呀。",
				"不要借着别人的力量去吓唬人，真正有本领才值得骄傲。",
			},
			{
				"science", "小水滴的奇幻旅行",
				"大海里住着一颗爱冒险的小水滴，名字叫嘀嗒。有一天，太阳公公把海面照得暖烘烘的，嘀嗒觉得身子越来越轻，竟然变成了透明的水蒸气，慢慢飘上了蓝天！\n在天空中，嘀嗒遇到了成千上万的小伙伴，它们手拉手抱在一起，变成了白白胖胖的云朵。风爷爷推着云朵飞过了高山、草原和城市。\n突然，冷空气吹了过来，云朵里的小水滴们越聚越重，变成了凉凉的小雨点，哗啦啦地落到了干渴的麦田里。\n嘀嗒滋润了绿油油的小苗，又顺着小溪欢快地流回大海，准备开始下一次旅行！",
				"这就是大自然神奇的水循环：蒸发、成云、下雨、汇入江海。",
			},
			{
				"science", "会发光的小萤火虫",
				"夏天的草丛里，点点是一只刚刚学会飞的小萤火虫。天黑后，它的尾巴突然亮起了一闪一闪的黄绿色小灯，像一颗会飞的小星星。\n小蜗牛好奇地问：点点，你的小灯烫不烫呀？点点摇摇头说：一点也不烫哦！我肚子里的发光素遇到氧气就会发光，几乎不发热，科学家管它叫冷光。\n原来，萤火虫发光不仅能照亮草叶，还是它们在黑夜里互相打招呼的秘密暗号。不同的闪光节奏，就像在说：你好呀，我在这里！\n大自然的每一种小动物，都有自己神奇的小本领呢。",
				"萤火虫尾巴发的是不烫手的冷光，用来在夜晚传递信号。",
			},
			{
				"science", "太阳公公晚上去哪了",
				"傍晚时分，红彤彤的太阳慢慢落到了西边山头后面。小蚂蚁揉着眼睛问：太阳公公是不是回家钻进被窝睡觉啦？\n猫头鹰博士笑着摇摇头说：太阳公公可从不睡觉！其实是我们住的地球像一个大陀螺，一直在慢慢地自己转圈圈。\n当中国这边转到背对太阳的一面时，天就黑了，我们迎来夜晚；而此时地球另一边的小朋友，正好迎来明亮的早晨呢。\n等地球再转半圈，明天一早，太阳公公又会准时从东边露脸啦！",
				"白天和黑夜交替，是因为地球一直在不停地自转。",
			},
		}
		for _, sd := range seeds {
			_, _ = s.db.Exec(
				`INSERT INTO stories(category, title, content, moral, is_ai) VALUES(?, ?, ?, ?, 0)`,
				sd.cat, sd.title, sd.content, sd.moral,
			)
		}
	}
	return nil
}

func (s *Store) ListStories(category string) ([]Story, error) {
	q := `SELECT id, category, title, content, moral, is_ai, datetime(created_at, 'localtime') FROM stories`
	args := []any{}
	if category != "" && category != "all" {
		q += ` WHERE category = ?`
		args = append(args, category)
	}
	q += ` ORDER BY id DESC`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Story, 0)
	for rows.Next() {
		var st Story
		var ai int
		if err := rows.Scan(&st.ID, &st.Category, &st.Title, &st.Content, &st.Moral, &ai, &st.CreatedAt); err != nil {
			return nil, err
		}
		st.IsAI = ai != 0
		out = append(out, st)
	}
	return out, rows.Err()
}

func (s *Store) GetStory(id int64) (Story, error) {
	var st Story
	var ai int
	err := s.db.QueryRow(
		`SELECT id, category, title, content, moral, is_ai, datetime(created_at, 'localtime') FROM stories WHERE id = ?`, id,
	).Scan(&st.ID, &st.Category, &st.Title, &st.Content, &st.Moral, &ai, &st.CreatedAt)
	st.IsAI = ai != 0
	return st, err
}

func (s *Store) CreateStory(st Story) (Story, error) {
	if st.Category == "" {
		st.Category = "bedtime"
	}
	ai := 0
	if st.IsAI {
		ai = 1
	}
	res, err := s.db.Exec(
		`INSERT INTO stories(category, title, content, moral, is_ai) VALUES(?, ?, ?, ?, ?)`,
		st.Category, st.Title, st.Content, st.Moral, ai,
	)
	if err != nil {
		return st, err
	}
	st.ID, _ = res.LastInsertId()
	st.CreatedAt = time.Now().Format("2006-01-02 15:04")
	return st, nil
}

func (s *Store) DeleteStory(id int64) error {
	_, err := s.db.Exec(`DELETE FROM stories WHERE id = ?`, id)
	return err
}
