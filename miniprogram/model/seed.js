module.exports = {
  "app": {
    "name": "星禾小灶",
    "family": "林家",
    "familyName": "林家的小灶",
    "me": "小雨"
  },
  "members": [
    {
      "name": "妈妈",
      "color": "#C9430E",
      "role": "掌勺，红烧和糖醋"
    },
    {
      "name": "爸爸",
      "color": "#2A62C9",
      "role": "快手菜担当"
    },
    {
      "name": "外婆",
      "color": "#8A6A2E",
      "role": "汤和蒸菜"
    },
    {
      "name": "小雨",
      "color": "#A8326E",
      "role": "我 · 偶尔下厨"
    }
  ],
  "externalAuthors": {
    "上海外婆菜": {
      "color": "#6B5B95"
    },
    "楼下王阿姨": {
      "color": "#2E7D6B"
    },
    "一人食小林": {
      "color": "#B8742A"
    },
    "阿杰的厨房": {
      "color": "#4F6D8C"
    }
  },
  "enums": {
    "cats": [
      "荤菜",
      "素菜",
      "汤",
      "主食"
    ],
    "levels": [
      "简单",
      "中等",
      "有点难"
    ],
    "heats": [
      "大火",
      "中火",
      "小火",
      "备菜"
    ],
    "channels": [
      "推荐",
      "家常菜",
      "快手菜",
      "下饭",
      "主食",
      "汤羹"
    ],
    "mealTypes": [
      "早餐",
      "午餐",
      "晚餐",
      "加餐"
    ],
    "shopCats": [
      "肉禽蛋",
      "蔬菜豆制品",
      "主食干货",
      "调料",
      "其他"
    ]
  },
  "defaults": {
    "diners": 4,
    "cookCount": 18,
    "pantry": [
      "盐",
      "糖",
      "冰糖",
      "生抽",
      "老抽",
      "料酒",
      "食用油",
      "香油",
      "白醋",
      "香醋",
      "蚝油",
      "淀粉"
    ],
    "following": [
      "妈妈",
      "上海外婆菜"
    ],
    "mealType": "晚餐",
    "mealDate": "2026-11-26"
  },
  "arrangements": [
    {
      "id": "a0",
      "date": "2026-11-24",
      "mealType": "晚餐",
      "dishIds": [
        {
          "id": "jc",
          "by": "小雨"
        },
        {
          "id": "xlh",
          "by": "小雨"
        }
      ],
      "createdAt": "2026-11-24",
      "completed": true,
      "completedAt": "2026-11-24",
      "dishNames": [
        "可乐鸡翅",
        "蒜蓉西兰花"
      ]
    },
    {
      "id": "a1",
      "date": "2026-11-26",
      "mealType": "午餐",
      "dishIds": [
        {
          "id": "fqd",
          "by": "爸爸"
        },
        {
          "id": "cybm",
          "by": "爸爸"
        }
      ],
      "createdAt": "2026-11-26",
      "completed": true,
      "completedAt": "2026-11-26",
      "dishNames": [
        "番茄太阳蛋",
        "葱油拌面"
      ]
    },
    {
      "id": "a2",
      "date": "2026-11-26",
      "mealType": "晚餐",
      "dishIds": [
        {
          "id": "hsr",
          "by": "妈妈"
        },
        {
          "id": "yu",
          "by": "外婆"
        },
        {
          "id": "td",
          "by": "小雨"
        }
      ],
      "createdAt": "2026-11-26",
      "completed": false,
      "completedAt": null,
      "dishNames": [
        "红烧肉",
        "清蒸鲈鱼",
        "酸辣土豆丝"
      ]
    },
    {
      "id": "a3",
      "date": "2026-11-26",
      "mealType": "早餐",
      "dishIds": [
        {
          "id": "zcdh",
          "by": "外婆"
        }
      ],
      "createdAt": "2026-11-26",
      "completed": false,
      "completedAt": null,
      "dishNames": [
        "海带鸡蛋汤"
      ]
    }
  ],
  "recipes": [
    {
      "source": "family",
      "from": "",
      "createdBy": "妈妈",
      "note": "肉块切得比麻将大一圈，炖完才不会缩成小粒。",
      "id": "hsr",
      "name": "红烧肉",
      "who": "妈妈",
      "cat": "荤菜",
      "level": "中等",
      "base": 3,
      "img": "hsr",
      "made": 12,
      "last": "2026-11-15",
      "fav": true,
      "ingredients": [
        [
          "五花肉",
          "500",
          "g"
        ],
        [
          "冰糖",
          "25",
          "g"
        ],
        [
          "生抽",
          "2",
          "勺"
        ],
        [
          "老抽",
          "1",
          "勺"
        ],
        [
          "料酒",
          "2",
          "勺"
        ],
        [
          "姜",
          "3",
          "片"
        ],
        [
          "葱",
          "2",
          "根"
        ],
        [
          "八角",
          "2",
          "颗"
        ]
      ],
      "steps": [
        {
          "t": "五花肉切 3 厘米见方的块，冷水下锅，加两片姜、一勺料酒，煮开后再焯 3 分钟，捞出用温水洗净。",
          "heat": "中火",
          "min": 5,
          "tip": ""
        },
        {
          "t": "锅里放一点油，下冰糖，小火慢慢炒到枣红色、冒细密的小泡。",
          "heat": "小火",
          "min": 5,
          "tip": "糖色一冒小泡就马上下肉，晚几秒就发苦。"
        },
        {
          "t": "倒入五花肉翻炒，每块都裹上糖色，沿锅边淋生抽、老抽、料酒。",
          "heat": "大火",
          "min": 5,
          "tip": ""
        },
        {
          "t": "加热水没过肉，放葱段、姜片、八角，盖上盖子炖。",
          "heat": "小火",
          "min": 50,
          "tip": "一定加热水，冷水会让肉发紧。中途别老开盖。"
        },
        {
          "t": "开盖转大火收汁，汤汁浓到能挂在肉上就关火。",
          "heat": "大火",
          "min": 10,
          "tip": ""
        }
      ],
      "totalMin": 75
    },
    {
      "source": "family",
      "from": "",
      "createdBy": "妈妈",
      "note": "",
      "id": "tcpg",
      "name": "糖醋排骨",
      "who": "妈妈",
      "cat": "荤菜",
      "level": "中等",
      "base": 3,
      "img": "tcpg",
      "made": 10,
      "last": "2026-11-12",
      "fav": false,
      "ingredients": [
        [
          "肋排",
          "500",
          "g"
        ],
        [
          "冰糖",
          "30",
          "g"
        ],
        [
          "香醋",
          "4",
          "勺"
        ],
        [
          "生抽",
          "2",
          "勺"
        ],
        [
          "料酒",
          "1",
          "勺"
        ],
        [
          "姜",
          "3",
          "片"
        ],
        [
          "白芝麻",
          "少许",
          ""
        ]
      ],
      "steps": [
        {
          "t": "排骨冷水下锅，加姜片料酒焯水，撇去浮沫后捞出沥干。",
          "heat": "中火",
          "min": 8,
          "tip": ""
        },
        {
          "t": "少油把排骨煎到两面微黄。",
          "heat": "中火",
          "min": 7,
          "tip": ""
        },
        {
          "t": "加冰糖、生抽、三勺香醋和热水没过排骨，盖盖炖。",
          "heat": "小火",
          "min": 25,
          "tip": "醋分两次放，最后一勺留到收汁时，酸味更香。"
        },
        {
          "t": "转大火收汁，淋最后一勺醋，撒白芝麻。",
          "heat": "大火",
          "min": 5,
          "tip": ""
        }
      ],
      "totalMin": 45
    },
    {
      "source": "family",
      "from": "",
      "createdBy": "小雨",
      "note": "",
      "id": "jc",
      "name": "可乐鸡翅",
      "who": "小雨",
      "cat": "荤菜",
      "level": "简单",
      "base": 3,
      "img": "jc",
      "made": 9,
      "last": "2026-11-19",
      "fav": true,
      "ingredients": [
        [
          "鸡中翅",
          "10",
          "只"
        ],
        [
          "可乐",
          "330",
          "ml"
        ],
        [
          "生抽",
          "2",
          "勺"
        ],
        [
          "老抽",
          "0.5",
          "勺"
        ],
        [
          "姜",
          "3",
          "片"
        ],
        [
          "白芝麻",
          "少许",
          ""
        ]
      ],
      "steps": [
        {
          "t": "鸡翅两面各划两刀，冷水下锅焯水后擦干。",
          "heat": "中火",
          "min": 6,
          "tip": ""
        },
        {
          "t": "少油把鸡翅煎到两面金黄。",
          "heat": "中火",
          "min": 6,
          "tip": "皮朝下先煎，别急着翻。"
        },
        {
          "t": "倒入可乐没过鸡翅，加生抽、老抽、姜片，盖盖焖。",
          "heat": "小火",
          "min": 20,
          "tip": ""
        },
        {
          "t": "大火收汁到浓稠发亮，撒白芝麻。",
          "heat": "大火",
          "min": 5,
          "tip": ""
        }
      ],
      "totalMin": 37
    },
    {
      "source": "family",
      "from": "",
      "createdBy": "外婆",
      "note": "",
      "id": "yu",
      "name": "清蒸鲈鱼",
      "who": "外婆",
      "cat": "荤菜",
      "level": "中等",
      "base": 3,
      "img": "yu",
      "made": 7,
      "last": "2026-11-08",
      "fav": false,
      "ingredients": [
        [
          "鲈鱼",
          "1",
          "条"
        ],
        [
          "姜",
          "1",
          "块"
        ],
        [
          "葱",
          "3",
          "根"
        ],
        [
          "蒸鱼豉油",
          "3",
          "勺"
        ],
        [
          "料酒",
          "1",
          "勺"
        ],
        [
          "食用油",
          "2",
          "勺"
        ]
      ],
      "steps": [
        {
          "t": "鱼背划两刀，抹料酒，肚子里和鱼身上铺姜片葱段，腌一会儿。",
          "heat": "备菜",
          "min": 10,
          "tip": ""
        },
        {
          "t": "水开后上锅蒸。",
          "heat": "大火",
          "min": 10,
          "tip": "一斤左右的鱼蒸 8 到 10 分钟，宁可少不要多。"
        },
        {
          "t": "关火不开盖，焖一下，倒掉盘里的腥水，换新葱丝姜丝。",
          "heat": "备菜",
          "min": 3,
          "tip": ""
        },
        {
          "t": "淋蒸鱼豉油，烧一勺滚油浇上去。",
          "heat": "大火",
          "min": 2,
          "tip": ""
        }
      ],
      "totalMin": 25
    },
    {
      "source": "family",
      "from": "",
      "createdBy": "爸爸",
      "note": "",
      "id": "fqd",
      "name": "番茄太阳蛋",
      "who": "爸爸",
      "cat": "素菜",
      "level": "简单",
      "base": 3,
      "img": "fqd",
      "made": 21,
      "last": "2026-11-22",
      "fav": false,
      "ingredients": [
        [
          "番茄",
          "2",
          "个"
        ],
        [
          "鸡蛋",
          "3",
          "个"
        ],
        [
          "小葱",
          "1",
          "根"
        ],
        [
          "糖",
          "1",
          "小勺"
        ],
        [
          "盐",
          "适量",
          ""
        ]
      ],
      "steps": [
        {
          "t": "番茄顶上划十字，烫一下去皮切块。",
          "heat": "备菜",
          "min": 3,
          "tip": ""
        },
        {
          "t": "鸡蛋整个打进锅里煎成太阳蛋，盛出。",
          "heat": "中火",
          "min": 4,
          "tip": ""
        },
        {
          "t": "番茄下锅炒出汁，加糖和盐。",
          "heat": "大火",
          "min": 5,
          "tip": ""
        },
        {
          "t": "太阳蛋放回去，让汤汁裹一裹，撒葱花。",
          "heat": "中火",
          "min": 3,
          "tip": ""
        }
      ],
      "totalMin": 15
    },
    {
      "source": "family",
      "from": "",
      "createdBy": "爸爸",
      "note": "",
      "id": "mpdf",
      "name": "麻婆豆腐",
      "who": "爸爸",
      "cat": "素菜",
      "level": "简单",
      "base": 3,
      "img": "mpdf",
      "made": 14,
      "last": "2026-11-21",
      "fav": false,
      "ingredients": [
        [
          "嫩豆腐",
          "1",
          "盒"
        ],
        [
          "郫县豆瓣",
          "1",
          "勺"
        ],
        [
          "花椒粉",
          "少许",
          ""
        ],
        [
          "蒜",
          "3",
          "瓣"
        ],
        [
          "小葱",
          "1",
          "根"
        ],
        [
          "淀粉",
          "1",
          "勺"
        ]
      ],
      "steps": [
        {
          "t": "豆腐切小块，泡在淡盐水里。",
          "heat": "备菜",
          "min": 5,
          "tip": ""
        },
        {
          "t": "蒜末和豆瓣下锅炒出红油。",
          "heat": "中火",
          "min": 4,
          "tip": ""
        },
        {
          "t": "加半碗水，下豆腐轻轻推，煮入味。",
          "heat": "小火",
          "min": 6,
          "tip": "用锅铲背推，别翻，豆腐才不碎。"
        },
        {
          "t": "分两次勾芡，出锅撒花椒粉和葱花。",
          "heat": "大火",
          "min": 3,
          "tip": ""
        }
      ],
      "totalMin": 18
    },
    {
      "source": "family",
      "from": "",
      "createdBy": "爸爸",
      "note": "",
      "id": "td",
      "name": "酸辣土豆丝",
      "who": "爸爸",
      "cat": "素菜",
      "level": "简单",
      "base": 3,
      "img": "td",
      "made": 18,
      "last": "2026-11-20",
      "fav": false,
      "ingredients": [
        [
          "土豆",
          "2",
          "个"
        ],
        [
          "干辣椒",
          "4",
          "个"
        ],
        [
          "青椒",
          "1",
          "个"
        ],
        [
          "白醋",
          "2",
          "勺"
        ],
        [
          "盐",
          "适量",
          ""
        ]
      ],
      "steps": [
        {
          "t": "土豆切细丝，泡水洗掉淀粉，沥干。",
          "heat": "备菜",
          "min": 8,
          "tip": "泡到水不浑为止，炒出来才脆。"
        },
        {
          "t": "热油爆香干辣椒，下土豆丝和青椒丝快炒。",
          "heat": "大火",
          "min": 4,
          "tip": ""
        },
        {
          "t": "沿锅边烹白醋，加盐翻匀出锅。",
          "heat": "大火",
          "min": 2,
          "tip": ""
        }
      ],
      "totalMin": 14
    },
    {
      "source": "family",
      "from": "",
      "createdBy": "小雨",
      "note": "",
      "id": "xlh",
      "name": "蒜蓉西兰花",
      "who": "小雨",
      "cat": "素菜",
      "level": "简单",
      "base": 3,
      "img": "xlh",
      "made": 16,
      "last": "2026-11-23",
      "fav": false,
      "ingredients": [
        [
          "西兰花",
          "1",
          "颗"
        ],
        [
          "蒜",
          "5",
          "瓣"
        ],
        [
          "蚝油",
          "1",
          "勺"
        ],
        [
          "盐",
          "适量",
          ""
        ]
      ],
      "steps": [
        {
          "t": "西兰花掰小朵，盐水泡 10 分钟，蒜切末。",
          "heat": "备菜",
          "min": 4,
          "tip": ""
        },
        {
          "t": "水里加几滴油和盐，焯一下捞出。",
          "heat": "大火",
          "min": 2,
          "tip": ""
        },
        {
          "t": "蒜末炒香，下西兰花和蚝油翻匀。",
          "heat": "大火",
          "min": 3,
          "tip": ""
        }
      ],
      "totalMin": 9
    },
    {
      "source": "family",
      "from": "",
      "createdBy": "外婆",
      "note": "",
      "id": "tang",
      "name": "清炖排骨汤",
      "who": "外婆",
      "cat": "汤",
      "level": "简单",
      "base": 4,
      "img": "tang",
      "made": 6,
      "last": "2026-11-02",
      "fav": true,
      "ingredients": [
        [
          "排骨",
          "500",
          "g"
        ],
        [
          "冬瓜",
          "300",
          "g"
        ],
        [
          "姜",
          "4",
          "片"
        ],
        [
          "枸杞",
          "1",
          "小把"
        ],
        [
          "盐",
          "适量",
          ""
        ]
      ],
      "steps": [
        {
          "t": "排骨冷水下锅焯水，洗净浮沫。",
          "heat": "中火",
          "min": 8,
          "tip": ""
        },
        {
          "t": "换一锅清水，放排骨姜片，大火烧开。",
          "heat": "大火",
          "min": 7,
          "tip": ""
        },
        {
          "t": "转小火慢炖，冬瓜在最后 20 分钟放。",
          "heat": "小火",
          "min": 70,
          "tip": "盐最后放，早放肉会柴。"
        },
        {
          "t": "撒枸杞，加盐调味。",
          "heat": "中火",
          "min": 5,
          "tip": ""
        }
      ],
      "totalMin": 90
    },
    {
      "source": "family",
      "from": "",
      "createdBy": "外婆",
      "note": "",
      "id": "zcdh",
      "name": "海带鸡蛋汤",
      "who": "外婆",
      "cat": "汤",
      "level": "简单",
      "base": 3,
      "img": "zcdh",
      "made": 8,
      "last": "2026-11-17",
      "fav": false,
      "ingredients": [
        [
          "海带",
          "1",
          "小把"
        ],
        [
          "鸡蛋",
          "2",
          "个"
        ],
        [
          "虾皮",
          "少许",
          ""
        ],
        [
          "葱花",
          "少许",
          ""
        ],
        [
          "香油",
          "几滴",
          ""
        ]
      ],
      "steps": [
        {
          "t": "海带泡发洗净，鸡蛋打散。",
          "heat": "备菜",
          "min": 5,
          "tip": ""
        },
        {
          "t": "水烧开，下海带和虾皮煮。",
          "heat": "大火",
          "min": 5,
          "tip": ""
        },
        {
          "t": "转中火，细细淋入蛋液，别马上搅。",
          "heat": "中火",
          "min": 3,
          "tip": ""
        },
        {
          "t": "加盐、香油、葱花。",
          "heat": "小火",
          "min": 2,
          "tip": ""
        }
      ],
      "totalMin": 15
    },
    {
      "source": "family",
      "from": "",
      "createdBy": "爸爸",
      "note": "",
      "id": "cybm",
      "name": "葱油拌面",
      "who": "爸爸",
      "cat": "主食",
      "level": "简单",
      "base": 2,
      "img": "cybm",
      "made": 11,
      "last": "2026-11-24",
      "fav": false,
      "ingredients": [
        [
          "细面",
          "200",
          "g"
        ],
        [
          "小葱",
          "1",
          "把"
        ],
        [
          "老抽",
          "2",
          "勺"
        ],
        [
          "生抽",
          "2",
          "勺"
        ],
        [
          "糖",
          "1",
          "勺"
        ]
      ],
      "steps": [
        {
          "t": "小葱洗净，切成长段，葱白葱绿分开。",
          "heat": "备菜",
          "min": 3,
          "tip": ""
        },
        {
          "t": "冷油下葱白，再下葱绿，小火熬到焦黄，加酱油和糖。",
          "heat": "小火",
          "min": 12,
          "tip": "葱要熬到发脆，颜色深褐才香。"
        },
        {
          "t": "另起锅煮面，煮好过一下凉水。",
          "heat": "大火",
          "min": 4,
          "tip": ""
        },
        {
          "t": "面里浇葱油拌匀。",
          "heat": "备菜",
          "min": 1,
          "tip": ""
        }
      ],
      "totalMin": 20
    }
  ],
  "discoverRecipes": [
    {
      "id": "cyb",
      "name": "葱油饼",
      "who": "上海外婆菜",
      "cat": "主食",
      "level": "中等",
      "base": 3,
      "img": "cyb",
      "ingredients": [
        [
          "面粉",
          "300",
          "g"
        ],
        [
          "温水",
          "180",
          "ml"
        ],
        [
          "小葱",
          "1",
          "把"
        ],
        [
          "猪油",
          "2",
          "勺"
        ],
        [
          "盐",
          "适量",
          ""
        ]
      ],
      "steps": [
        {
          "t": "面粉加温水揉成软面团，盖上醒面。",
          "heat": "备菜",
          "min": 20,
          "tip": ""
        },
        {
          "t": "擀薄刷猪油撒葱花和盐，卷起盘成圈再擀开。",
          "heat": "备菜",
          "min": 8,
          "tip": ""
        },
        {
          "t": "平底锅少油，两面煎到金黄起层。",
          "heat": "小火",
          "min": 10,
          "tip": "火要小，一面煎 4 到 5 分钟。"
        }
      ],
      "totalMin": 38
    },
    {
      "id": "qz",
      "name": "红烧茄子",
      "who": "楼下王阿姨",
      "cat": "素菜",
      "level": "简单",
      "base": 3,
      "img": "qz",
      "ingredients": [
        [
          "长茄子",
          "2",
          "根"
        ],
        [
          "蒜",
          "4",
          "瓣"
        ],
        [
          "生抽",
          "2",
          "勺"
        ],
        [
          "蚝油",
          "1",
          "勺"
        ],
        [
          "糖",
          "1",
          "小勺"
        ]
      ],
      "steps": [
        {
          "t": "茄子切条，撒一点盐腌出水，挤干。",
          "heat": "备菜",
          "min": 5,
          "tip": ""
        },
        {
          "t": "少油把茄子煎软。",
          "heat": "中火",
          "min": 6,
          "tip": "先腌后煎，茄子就不吸油。"
        },
        {
          "t": "蒜末炒香，倒入调好的酱汁，翻匀收汁。",
          "heat": "大火",
          "min": 4,
          "tip": ""
        }
      ],
      "totalMin": 15
    },
    {
      "id": "dcf",
      "name": "蛋炒饭",
      "who": "一人食小林",
      "cat": "主食",
      "level": "简单",
      "base": 1,
      "img": "dcf",
      "ingredients": [
        [
          "隔夜米饭",
          "1",
          "碗"
        ],
        [
          "鸡蛋",
          "2",
          "个"
        ],
        [
          "小葱",
          "1",
          "根"
        ],
        [
          "盐",
          "适量",
          ""
        ]
      ],
      "steps": [
        {
          "t": "隔夜饭用手抓散，鸡蛋打散。",
          "heat": "备菜",
          "min": 3,
          "tip": ""
        },
        {
          "t": "热锅热油，蛋液炒成小块。",
          "heat": "大火",
          "min": 2,
          "tip": ""
        },
        {
          "t": "下米饭快速翻炒到粒粒分开，加盐和葱花。",
          "heat": "大火",
          "min": 5,
          "tip": ""
        }
      ],
      "totalMin": 10
    },
    {
      "id": "lbhg",
      "name": "拍黄瓜",
      "who": "阿杰的厨房",
      "cat": "素菜",
      "level": "简单",
      "base": 3,
      "img": "lbhg",
      "ingredients": [
        [
          "黄瓜",
          "2",
          "根"
        ],
        [
          "蒜",
          "4",
          "瓣"
        ],
        [
          "香醋",
          "2",
          "勺"
        ],
        [
          "生抽",
          "1",
          "勺"
        ],
        [
          "辣椒油",
          "1",
          "勺"
        ]
      ],
      "steps": [
        {
          "t": "黄瓜拍裂切段，撒盐腌一会儿，倒掉水。",
          "heat": "备菜",
          "min": 8,
          "tip": ""
        },
        {
          "t": "蒜末加醋、生抽、辣椒油调汁，倒进去拌匀。",
          "heat": "备菜",
          "min": 2,
          "tip": ""
        }
      ],
      "totalMin": 10
    },
    {
      "id": "xht",
      "name": "鲜肉馄饨",
      "who": "上海外婆菜",
      "cat": "主食",
      "level": "中等",
      "base": 2,
      "img": "xht",
      "ingredients": [
        [
          "馄饨皮",
          "30",
          "张"
        ],
        [
          "猪肉馅",
          "250",
          "g"
        ],
        [
          "紫菜",
          "1",
          "小片"
        ],
        [
          "虾皮",
          "少许",
          ""
        ],
        [
          "葱花",
          "少许",
          ""
        ]
      ],
      "steps": [
        {
          "t": "肉馅加盐、生抽、葱姜水朝一个方向搅上劲，包成馄饨。",
          "heat": "备菜",
          "min": 20,
          "tip": ""
        },
        {
          "t": "水开下馄饨，浮起后再煮一分钟。",
          "heat": "大火",
          "min": 4,
          "tip": ""
        },
        {
          "t": "碗里放紫菜、虾皮、猪油和盐，冲入热汤。",
          "heat": "备菜",
          "min": 2,
          "tip": ""
        }
      ],
      "totalMin": 26
    }
  ],
  "posts": [
    {
      "liked": false,
      "collected": true,
      "savedAs": null,
      "familyRecipeId": null,
      "recipeId": "xht",
      "dist": 2.4,
      "id": "p6",
      "author": "上海外婆菜",
      "title": "一碗鲜肉馄饨，汤底才是灵魂",
      "body": "汤底不用高汤：紫菜、虾皮、一小块猪油、几粒盐，开水一冲就香。馅一定朝一个方向搅，搅到发黏。",
      "img": "xht",
      "ratio": 1.2,
      "tags": [
        "主食",
        "汤羹",
        "家常菜"
      ],
      "likes": 3102,
      "collects": 1840,
      "date": "2026-11-25",
      "comments": [
        {
          "who": "一人食小林",
          "text": "猪油这一步真的不能省",
          "date": "2026-11-25"
        },
        {
          "who": "楼下王阿姨",
          "text": "我们家也是这么冲汤的",
          "date": "2026-11-25"
        }
      ]
    },
    {
      "liked": false,
      "collected": false,
      "savedAs": null,
      "familyRecipeId": null,
      "recipeId": "cyb",
      "dist": 2.4,
      "id": "p2",
      "author": "上海外婆菜",
      "title": "外婆的葱油饼，层多到数不清",
      "body": "面要软，醒足 20 分钟。擀的时候别怕薄，猪油刷满，卷起来盘一圈再擀，层就出来了。",
      "img": "cyb",
      "ratio": 1.25,
      "tags": [
        "主食",
        "家常菜"
      ],
      "likes": 2341,
      "collects": 1288,
      "date": "2026-11-23",
      "comments": [
        {
          "who": "阿杰的厨房",
          "text": "试了，真的起层了",
          "date": "2026-11-24"
        }
      ]
    },
    {
      "liked": false,
      "collected": false,
      "savedAs": null,
      "familyRecipeId": "hsr",
      "recipeId": null,
      "dist": null,
      "id": "p8",
      "author": "妈妈",
      "title": "红烧肉第 12 次，糖色终于不发苦了",
      "body": "诀窍就一句：糖一冒小泡马上下肉。今天炖了 50 分钟，小雨吃了三块。",
      "img": "hsr",
      "ratio": 1,
      "tags": [
        "家常菜",
        "下饭"
      ],
      "likes": 36,
      "collects": 4,
      "date": "2026-11-15",
      "comments": [
        {
          "who": "外婆",
          "text": "颜色正",
          "date": "2026-11-15"
        },
        {
          "who": "小雨",
          "text": "下次多做点",
          "date": "2026-11-15"
        }
      ]
    },
    {
      "liked": false,
      "collected": true,
      "savedAs": null,
      "familyRecipeId": null,
      "recipeId": "qz",
      "dist": 0.3,
      "id": "p3",
      "author": "楼下王阿姨",
      "title": "茄子不吸油的秘诀：先腌后煎",
      "body": "切条撒盐腌 5 分钟，挤掉水再下锅，一点点油就能煎软，比油炸的还香。",
      "img": "qz",
      "ratio": 1.25,
      "tags": [
        "下饭",
        "家常菜",
        "快手菜"
      ],
      "likes": 876,
      "collects": 512,
      "date": "2026-11-24",
      "comments": [
        {
          "who": "一人食小林",
          "text": "收藏了，明天就做",
          "date": "2026-11-24"
        }
      ]
    },
    {
      "liked": false,
      "collected": false,
      "savedAs": null,
      "familyRecipeId": null,
      "recipeId": "dcf",
      "dist": 5.1,
      "id": "p4",
      "author": "一人食小林",
      "title": "下班 10 分钟，粒粒分明的蛋炒饭",
      "body": "隔夜饭先用手抓散，锅一定要烧到冒烟。一个人吃饭也要好好吃。",
      "img": "dcf",
      "ratio": 0.95,
      "tags": [
        "快手菜",
        "主食"
      ],
      "likes": 1520,
      "collects": 960,
      "date": "2026-11-22",
      "comments": []
    },
    {
      "liked": false,
      "collected": false,
      "savedAs": null,
      "familyRecipeId": "jc",
      "recipeId": null,
      "dist": null,
      "id": "p1",
      "author": "小雨",
      "title": "第一次做可乐鸡翅，被全家夸了",
      "body": "皮朝下先煎，别急着翻。可乐没过鸡翅，最后收汁的时候守在锅边。",
      "img": "jc",
      "ratio": 1,
      "tags": [
        "家常菜",
        "下饭"
      ],
      "likes": 128,
      "collects": 23,
      "date": "2026-11-19",
      "comments": [
        {
          "who": "妈妈",
          "text": "比我做得好",
          "date": "2026-11-19"
        }
      ]
    },
    {
      "liked": false,
      "collected": false,
      "savedAs": null,
      "familyRecipeId": null,
      "recipeId": "lbhg",
      "dist": 1.6,
      "id": "p5",
      "author": "阿杰的厨房",
      "title": "一年四季都离不开的拍黄瓜",
      "body": "不开火，十分钟。拍完先用盐杀一下水，汁才挂得住。",
      "img": "lbhg",
      "ratio": 1.25,
      "tags": [
        "快手菜",
        "家常菜"
      ],
      "likes": 432,
      "collects": 301,
      "date": "2026-11-21",
      "comments": []
    },
    {
      "liked": false,
      "collected": false,
      "savedAs": null,
      "familyRecipeId": null,
      "recipeId": null,
      "dist": 1.6,
      "id": "p7",
      "author": "阿杰的厨房",
      "title": "素版麻婆豆腐，比放肉的还下饭",
      "body": "不放肉末，豆瓣多炒一会儿，红油出来了味道一样足。",
      "img": "mpdf",
      "ratio": 1,
      "tags": [
        "下饭"
      ],
      "likes": 655,
      "collects": 210,
      "date": "2026-11-20",
      "comments": []
    }
  ]
}
