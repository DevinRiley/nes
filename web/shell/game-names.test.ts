import assert from "node:assert/strict";
import { test } from "node:test";
import { artUrls, parseNames, shortName } from "./game-names.js";

const database = `clrmamepro (
	name "Nintendo - Nintendo Entertainment System"
)

game (
	name "Contra (USA)"
	region "USA"
	rom ( name "Contra (USA).nes" size 131088 crc 52CD5CD8 md5 CDF7 )
)

game (
	name "Contra (USA)"
	rom ( name "Contra (USA).unh" size 131072 crc F6035030 )
)

game (
	name "Adventures of \\"Quote\\" (USA)"
	rom ( name "x.nes" crc 0000000a )
)
`;

test("games are named by their checksums", () => {
  const names = parseNames(database);
  assert.equal(names.get(0x52cd5cd8), "Contra (USA)");
  assert.equal(names.get(0xf6035030), "Contra (USA)");
  assert.equal(names.get(0xa), 'Adventures of \\"Quote\\" (USA)');
  assert.equal(names.size, 3);
});

test("names are shortened, and pictures found by them", () => {
  assert.equal(shortName("Contra (USA)"), "Contra");
  assert.equal(shortName("Street Fighter II Turbo (USA) (Rev 1)"), "Street Fighter II Turbo");
  assert.equal(shortName("(Weird)"), "(Weird)");
  const nes = { system: "Nintendo - Nintendo Entertainment System", headerless: (rom: Uint8Array) => rom };
  assert.deepEqual(artUrls(nes, "Kirby's Adventure: A/B (USA)"), [
    "https://raw.githubusercontent.com/libretro-thumbnails/Nintendo_-_Nintendo_Entertainment_System/master/Named_Boxarts/Kirby's%20Adventure_%20A_B%20(USA).png",
    "https://raw.githubusercontent.com/libretro-thumbnails/Nintendo_-_Nintendo_Entertainment_System/master/Named_Titles/Kirby's%20Adventure_%20A_B%20(USA).png",
  ]);
});
