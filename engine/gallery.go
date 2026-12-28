package main

// The newer ready-made builds, added to the library after the first ones.

func init() {
	for i := range newer {
		f := newer[i].Build
		newer[i].Build = func(b *bld, o Opt) {
			was := b.calm
			b.calm = true
			f(b, o)
			b.calm = was
		}
	}
	presets = append(presets, newer...)
}

var newer = []Preset{
	{ID: "gazebo", Name: "Gazebo", Group: "Garden and street", About: "A raised pavilion with seats, a lantern and climbing roses", Styles: []string{"White and slate", "Dark oak and teal", "Cherry"}, Sizes: sml, Build: gazebo},
	{ID: "arbour", Name: "Rose arbour", Group: "Garden and street", About: "A covered walk with roses, seats and hanging lanterns", Styles: []string{"Dark oak", "Birch", "Spruce"}, Sizes: []string{"9 long", "15 long", "21 long"}, Build: arbour},
	{ID: "lamps", Name: "Lamp posts", Group: "Garden and street", About: "One, a pair, or an avenue of six", Styles: []string{"Iron", "Timber", "Stone lantern", "Copper"}, Sizes: []string{"One", "A pair", "Six"}, Build: lamps, Blend: true},
	{ID: "park_corner", Name: "Park corner", Group: "Garden and street", About: "Benches round a tree in a raised bed, with lamps", Styles: []string{"Cherry", "Birch", "Oak"}, Sizes: one, Build: parkCorner},
	{ID: "statue", Name: "Statue", Group: "Garden and street", About: "A knight, a stag or a great brass sphere on a plinth", Styles: []string{"Grey stone", "White marble", "Aged copper"}, Sizes: []string{"Knight", "Stag", "Sphere"}, Build: statue, Blend: true},
	{ID: "cart", Name: "Cart", Group: "Garden and street", About: "Loaded up and ready to go", Styles: []string{"Flowers", "Hay", "Barrels", "Pumpkins"}, Sizes: []string{"Hand cart", "Wagon"}, Build: cart, Blend: true},
	{ID: "bee_garden", Name: "Bee garden", Group: "Garden and street", About: "Hives among drifts of flowers, inside a low stone wall", Styles: []string{"Oak", "Birch", "Cherry"}, Sizes: sml, Build: beeGarden},
	{ID: "zen_garden", Name: "Zen garden", Group: "Garden and street", About: "Raked gravel, mossy rocks, a pond and a red bridge", Styles: one, Sizes: []string{"Small", "Large"}, Build: zenGarden},
	{ID: "torii", Name: "Torii gates", Group: "Garden and street", About: "A single gate, three, or a tunnel of seven", Styles: []string{"Red", "Dark oak", "Stone"}, Sizes: []string{"One", "Three", "Seven"}, Build: torii, Blend: true},
	{ID: "standing_stones", Name: "Standing stones", Group: "Garden and street", About: "A mossy ring with an altar, and a few stones fallen", Styles: []string{"Grey", "Dark", "Red"}, Sizes: sml, Build: standingStones, Blend: true},
	{ID: "ruins", Name: "Abbey ruins", Group: "Garden and street", About: "Broken arches and columns, with a tree growing through", Styles: []string{"Grey stone", "Sandstone", "Deepslate"}, Sizes: sml, Build: ruins, Blend: true},
	{ID: "camp", Name: "Campsite", Group: "Garden and street", About: "Tents with beds, round a cooking fire", Styles: []string{"White and red", "Green", "Orange"}, Sizes: sml, Build: camp, Blend: true},
	{ID: "jetty", Name: "Jetty", Group: "Garden and street", About: "A landing stage and rowing boat, with its own bit of water", Styles: []string{"Spruce", "Oak", "Dark oak"}, Sizes: sml, Build: jetty, Blend: true},
	{ID: "tavern", Name: "Tavern", Group: "Furnished houses and shops", About: "A bar with a big fire, a kitchen, five guest rooms and the landlord's loft", Styles: styleNames(cosy), Sizes: one, Build: tavern},
	{ID: "farmhouse", Name: "Farmhouse", Group: "Furnished houses and shops", About: "Three bedrooms, a sitting room and kitchen, with a verandah on two sides", Styles: styleNames(farmhouses), Sizes: one, Build: farmhouse},
	{ID: "bakery", Name: "Bakery", Group: "Furnished houses and shops", About: "Ovens and a cake counter, tables outside, and a flat upstairs", Styles: []string{"Brick and red", "Plaster and blue", "Stone and orange"}, Sizes: one, Build: bakery},
	{ID: "wizard_tower", Name: "Wizard's tower", Group: "Furnished houses and shops", About: "Five round rooms: study, library, laboratory, bedroom and a telescope at the top", Styles: []string{"Purple", "Copper", "Blue and gold"}, Sizes: one, Build: wizardTower},
	{ID: "watermill", Name: "Watermill", Group: "Furnished houses and shops", About: "A turning wheel, working millstones and the miller's rooms above, with its own stream", Styles: []string{"Stone and slate", "Timber and plaster", "Brick and teal"}, Sizes: one, Build: watermill},
	{ID: "tea_house", Name: "Japanese house", Group: "Furnished houses and shops", About: "Straw mats, paper screens, a sunken hearth and a deck all round", Styles: []string{"Dark oak", "Spruce and teal", "Cherry"}, Sizes: one, Build: teaHouse},
	{ID: "burrow", Name: "Hillside burrow", Group: "Furnished houses and shops", About: "A home dug into a green hill, with a round door and a garden", Styles: []string{"Green door", "Blue door", "Yellow door"}, Sizes: one, Build: burrow},
	{ID: "mushroom_house", Name: "Mushroom house", Group: "Furnished houses and shops", About: "A kitchen in the stem and a round bedroom under the cap", Styles: []string{"Red", "Brown", "Warped"}, Sizes: one, Build: mushroomHouse},
	{ID: "glasshouse", Name: "Glasshouse", Group: "Furnished houses and shops", About: "An iron and glass palm house with a dome, beds, fruit trees and a fountain", Styles: []string{"White", "Verdigris", "Black"}, Sizes: sml, Build: glasshouse},
	{ID: "manor", Name: "Country manor", Group: "Grand buildings", About: "A sweeping double staircase, library, dining room, five bedrooms, attics, a garden room and a formal drive", Styles: []string{"Red brick", "Honey stone", "Grey stone"}, Sizes: one, Build: manor},
	{ID: "cathedral", Name: "Cathedral", Group: "Grand buildings", About: "A vaulted nave, rose window, flying buttresses, an organ, a tall spire and two bell towers", Styles: []string{"Grey stone", "White and copper", "Dark"}, Sizes: one, Build: cathedral},
	{ID: "grand_library", Name: "Grand library", Group: "Grand buildings", About: "A domed reading room under two galleries, with thousands of books", Styles: []string{"Honey stone", "Grey stone", "Red brick"}, Sizes: one, Build: grandLibrary},
	{ID: "station", Name: "Railway station", Group: "Grand buildings", About: "A glass train shed with a steam train, a booking hall, clock tower, café and offices", Styles: []string{"Red brick", "Honey stone", "Grey stone"}, Sizes: one, Build: railwayStation},
	{ID: "deco_tower", Name: "Art deco tower", Group: "Grand buildings", About: "A lobby, restaurant, offices, flats, a penthouse and a roof pool, with stairs to every floor", Styles: []string{"Pale stone", "Deepslate and copper", "Red brick"}, Sizes: []string{"8 floors", "14 floors", "22 floors"}, Build: decoTower},
	{ID: "marble_temple", Name: "Marble temple", Group: "Grand buildings", About: "A ring of columns round a hall with a golden statue, a long pool and a hidden treasury", Styles: []string{"White marble", "Sandstone", "Black and purple"}, Sizes: one, Build: marbleTemple},
}
