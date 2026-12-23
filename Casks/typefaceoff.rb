# Copyright © 2026 Michael Shields
# SPDX-License-Identifier: Apache-2.0

cask "typefaceoff" do
  version "0.20261223.5"
  sha256 "91ec30b5c2f08131c7cf5753cf1977fe1c770d07d639db27f2ff01f9c3ab7b7c"

  url "https://github.com/shields/typefaceoff/releases/download/v#{version}/TypefaceOff-#{version}.dmg"
  name "Typeface/Off"
  desc "Compare installed fonts, glyph shapes, and language coverage"
  homepage "https://typefaceoff.com/"

  depends_on macos: :sequoia

  app "TypefaceOff.app"
end
